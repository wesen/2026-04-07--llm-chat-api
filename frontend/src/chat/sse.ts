import { EventEnvelope } from './types';

export interface StreamOptions {
  baseUrl: string;
  conversationId: string;
  afterSeq: number;
  closeAfter?: number;
  signal: AbortSignal;
  onOpen: () => void;
  onEvent: (event: EventEnvelope) => void;
}

export async function streamConversationSSE(options: StreamOptions): Promise<void> {
  const url = new URL(`${options.baseUrl.replace(/\/$/, '')}/v1/chat/conversations/${options.conversationId}/events`);
  url.searchParams.set('after_seq', String(options.afterSeq));
  if (options.closeAfter) {
    url.searchParams.set('close_after', String(options.closeAfter));
  }

  const response = await fetch(url.toString(), {
    headers: { Accept: 'text/event-stream' },
    signal: options.signal,
  });
  if (!response.ok || !response.body) {
    throw new Error(`SSE stream failed: ${response.status}`);
  }

  options.onOpen();

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  while (true) {
    const { value, done } = await reader.read();
    if (done) {
      throw new Error('SSE stream ended');
    }
    buffer += decoder.decode(value, { stream: true });
    while (true) {
      const boundary = buffer.indexOf('\n\n');
      if (boundary === -1) break;
      const frame = buffer.slice(0, boundary);
      buffer = buffer.slice(boundary + 2);
      if (frame.startsWith(':')) {
        continue;
      }
      const dataLines = frame
        .split('\n')
        .filter((line) => line.startsWith('data:'))
        .map((line) => line.slice(5).trim());
      if (dataLines.length === 0) {
        continue;
      }
      options.onEvent(JSON.parse(dataLines.join('\n')) as EventEnvelope);
    }
  }
}
