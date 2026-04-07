import { ConversationSnapshot, Part } from './types';

function stripTrailingSlash(url: string) {
  return url.endsWith('/') ? url.slice(0, -1) : url;
}

async function readJSON<T>(response: Response): Promise<T> {
  const payload = await response.json();
  if (!response.ok) {
    throw new Error((payload as { error?: string }).error ?? `HTTP ${response.status}`);
  }
  return payload as T;
}

export async function createConversation(baseUrl: string): Promise<string> {
  const response = await fetch(`${stripTrailingSlash(baseUrl)}/v1/chat/conversations`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({}),
  });
  const payload = await readJSON<{ conversationId: string }>(response);
  return payload.conversationId;
}

export async function getConversation(baseUrl: string, conversationId: string): Promise<{ conversation: ConversationSnapshot; cursor: { lastSeq: number } }> {
  const response = await fetch(`${stripTrailingSlash(baseUrl)}/v1/chat/conversations/${conversationId}`);
  return readJSON(response);
}

export async function postMessage(baseUrl: string, conversationId: string, clientMessageId: string, parts: Part[]) {
  const response = await fetch(`${stripTrailingSlash(baseUrl)}/v1/chat/conversations/${conversationId}/messages`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      message: {
        clientMessageId,
        parts,
      },
    }),
  });
  return readJSON<{ conversationId: string; runId: string; messageId: string }>(response);
}

export async function cancelRun(baseUrl: string, runId: string) {
  const response = await fetch(`${stripTrailingSlash(baseUrl)}/v1/chat/runs/${runId}/cancel`, {
    method: 'POST',
  });
  return readJSON<{ ok: boolean }>(response);
}
