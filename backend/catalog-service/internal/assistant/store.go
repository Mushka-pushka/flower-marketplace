// Package assistant answers customer and seller questions from a small knowledge base
// stored in SereneDB: hybrid retrieval (BM25 + vectors) and generation with ai_generate.
package assistant

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/searchindex"
)

//go:embed schema.sql
var schemaSQL string

//go:embed faq.json
var faqJSON []byte

const (
	candidates  = 10 // candidates taken from each ranking before fusion
	topChunks   = 4  // chunks passed to the model
	maxKeywords = 8
)

// lexicalMaxDistance is the looser vector limit for chunks that also match the question's keywords.
// The strict limit (ASSISTANT_MAX_DISTANCE) lets a chunk through on vector closeness alone.
const lexicalMaxDistance = 0.25

// Chunk is a fragment of the knowledge base.
type Chunk struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Audience string   `json:"audience"`
	Body     string   `json:"body"`
	Distance *float64 `json:"-"` // cosine distance, nil when found by keywords only
}

// Store keeps and searches the knowledge base.
type Store struct {
	db          *pgxpool.Pool
	embedder    *searchindex.Embedder
	maxDistance float64
}

// NewStore creates a Store. Chunks farther from the question than maxDistance are not considered relevant.
func NewStore(db *pgxpool.Pool, embedder *searchindex.Embedder, maxDistance float64) *Store {
	return &Store{db: db, embedder: embedder, maxDistance: maxDistance}
}

// EnsureSchema creates the tables when they do not exist yet.
func (s *Store) EnsureSchema(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, "SELECT 1 FROM faq_idx LIMIT 1"); err == nil {
		return nil
	}
	for _, stmt := range strings.Split(schemaSQL, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := s.db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("create assistant schema: %w", err)
		}
	}
	return nil
}

// Seed replaces the knowledge base with the content of faq.json and embeds the chunks.
func (s *Store) Seed(ctx context.Context) error {
	var chunks []Chunk
	if err := json.Unmarshal(faqJSON, &chunks); err != nil {
		return fmt.Errorf("parse faq.json: %w", err)
	}
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		texts[i] = c.Title + ". " + c.Body
	}
	vectors, err := s.embedder.Embed(ctx, "passage", texts)
	if err != nil {
		return fmt.Errorf("embed faq: %w", err)
	}
	if _, err := s.db.Exec(ctx, "DELETE FROM faq_chunks"); err != nil {
		return fmt.Errorf("clear faq: %w", err)
	}
	for i, c := range chunks {
		vector, err := searchindex.VectorLiteral(vectors[i])
		if err != nil {
			return err
		}
		_, err = s.db.Exec(ctx,
			`INSERT INTO faq_chunks (id, title, audience, body, search_text, emb) VALUES ($1, $2, $3, $4, $5, `+vector+`)`,
			c.Slug, c.Title, c.Audience, c.Body, texts[i])
		if err != nil {
			return fmt.Errorf("insert faq chunk %s: %w", c.Slug, err)
		}
	}
	if _, err := s.db.Exec(ctx, "VACUUM (REFRESH_TABLE) faq_chunks"); err != nil {
		return fmt.Errorf("refresh faq index: %w", err)
	}
	return nil
}

// Retrieve returns the chunks most relevant to the question (BM25 on keywords plus vector search,
// fused with RRF). It returns nothing when no chunk is close enough to the question, so the caller
// can decline an off-topic question without calling the model.
func (s *Store) Retrieve(ctx context.Context, question string, audiences []string) ([]Chunk, error) {
	vectors, err := s.embedder.Embed(ctx, "query", []string{question})
	if err != nil {
		return nil, fmt.Errorf("embed question: %w", err)
	}
	vector, err := searchindex.VectorLiteral(vectors[0])
	if err != nil {
		return nil, err
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	placeholders := make([]string, len(audiences))
	for i, a := range audiences {
		placeholders[i] = arg(a)
	}
	audienceIn := strings.Join(placeholders, ", ")

	lexical := ""
	if words := keywords(question); len(words) > 0 {
		conds := make([]string, len(words))
		for i, w := range words {
			// keywords() keeps only letters and digits, so the word is safe to inline as a literal.
			conds[i] = "search_text @@ '" + w + "'"
		}
		lexical = fmt.Sprintf(`
			SELECT id, RANK() OVER (ORDER BY s DESC) AS rank, NULL::float8 AS dist, 1 AS lex FROM (
				SELECT id, BM25(faq_idx.tableoid) AS s FROM faq_idx
				WHERE (%s) AND audience IN (%s) ORDER BY s DESC LIMIT %d) lex
			UNION ALL`, strings.Join(conds, " OR "), audienceIn, candidates)
	}
	maxDistance := arg(lexicalMaxDistance)

	query := fmt.Sprintf(`
		WITH fused AS (%s
			SELECT id, RANK() OVER (ORDER BY dist) AS rank, dist::float8 AS dist, 0 AS lex FROM (
				SELECT id, emb <=> %s AS dist FROM faq_idx WHERE audience IN (%s) ORDER BY dist LIMIT %d) near
			WHERE dist < %s
		)
		SELECT c.id, c.title, c.audience, c.body, SUM(1.0 / (60 + f.rank))::float8 AS rrf,
			MIN(f.dist)::float8 AS dist, MAX(f.lex) AS lex
		FROM fused f JOIN faq_chunks c ON c.id = f.id
		GROUP BY c.id, c.title, c.audience, c.body
		ORDER BY rrf DESC, c.id LIMIT %d`,
		lexical, vector, audienceIn, candidates, maxDistance, topChunks)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("retrieve chunks: %w", err)
	}
	defer rows.Close()

	var result []Chunk
	for rows.Next() {
		var c Chunk
		var rrf float64
		var lex int
		if err := rows.Scan(&c.Slug, &c.Title, &c.Audience, &c.Body, &rrf, &c.Distance, &lex); err != nil {
			return nil, fmt.Errorf("scan chunk: %w", err)
		}
		// A chunk found by keywords alone has no vector distance and is not trusted.
		if c.Distance == nil {
			continue
		}
		// Close enough by vector alone, or looser but confirmed by the keywords.
		if *c.Distance >= s.maxDistance && lex == 0 {
			continue
		}
		result = append(result, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read chunks: %w", err)
	}
	return result, nil
}

var stopWords = map[string]bool{
	"как": true, "что": true, "где": true, "когда": true, "можно": true, "нужно": true, "надо": true,
	"мне": true, "меня": true, "это": true, "для": true, "или": true, "при": true, "если": true,
	"есть": true, "какие": true, "какой": true, "сколько": true, "почему": true, "чтобы": true,
	"вас": true, "вам": true, "ваш": true, "ваши": true, "они": true, "его": true, "она": true,
	"какая": true, "какое": true, "какую": true, "кто": true, "куда": true, "зачем": true,
	"кому": true, "какого": true,
}

// keywords extracts the significant words of a question for the BM25 branch.
func keywords(question string) []string {
	fields := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := make(map[string]bool, len(fields))
	words := make([]string, 0, maxKeywords)
	for _, w := range fields {
		if len([]rune(w)) < 3 || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		words = append(words, w)
		if len(words) == maxKeywords {
			break
		}
	}
	return words
}

// Generate asks the language model through the SereneDB secret. The insecure-endpoint switch is
// needed for the plain HTTP address of the local Ollama and is reset on the connection afterwards.
func (s *Store) Generate(ctx context.Context, system, prompt, secret string) (string, error) {
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		return "", fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SET sdb_ai_allow_insecure_endpoint = true"); err != nil {
		return "", fmt.Errorf("allow insecure endpoint: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "RESET sdb_ai_allow_insecure_endpoint")
	}()

	var answer *string
	if err := conn.QueryRow(ctx, "SELECT ai_generate($1, $2, secret_name := $3)", prompt, system, secret).Scan(&answer); err != nil {
		return "", fmt.Errorf("ai_generate: %w", err)
	}
	if answer == nil {
		return "", fmt.Errorf("ai_generate returned NULL")
	}
	return *answer, nil
}
