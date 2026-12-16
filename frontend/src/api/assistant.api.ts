import client from './client'

export type AssistantAudience = 'customer' | 'seller'
export type AssistantMode = 'generated' | 'fallback' | 'declined'

export interface AssistantSource {
  slug: string
  title: string
  distance?: number
}

export interface AssistantAnswer {
  answer: string
  mode: AssistantMode
  sources: AssistantSource[]
}

// Локальная модель может отвечать десятки секунд, поэтому таймаут увеличен
export const askAssistant = async (
  question: string,
  audience: AssistantAudience,
): Promise<AssistantAnswer> =>
  (await client.post('/catalog/assistant/ask', { question, audience }, { timeout: 60000 })).data