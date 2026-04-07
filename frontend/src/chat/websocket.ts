import { EventEnvelope } from './types';
import { StreamOptions } from './sse';

export function streamConversationWebSocket(options: StreamOptions): Promise<void> {
  return new Promise((resolve, reject) => {
    const base = options.baseUrl.replace(/^http/, 'ws').replace(/\/$/, '');
    const url = new URL(`${base}/v1/chat/conversations/${options.conversationId}/ws`);
    url.searchParams.set('after_seq', String(options.afterSeq));
    if (options.closeAfter) {
      url.searchParams.set('close_after', String(options.closeAfter));
    }

    const socket = new WebSocket(url.toString());
    let settled = false;

    const abort = () => {
      if (!settled) {
        settled = true;
        socket.close(1000, 'abort');
        resolve();
      }
    };

    options.signal.addEventListener('abort', abort, { once: true });

    socket.onopen = () => {
      options.onOpen();
    };
    socket.onmessage = (event) => {
      options.onEvent(JSON.parse(String(event.data)) as EventEnvelope);
    };
    socket.onerror = () => {
      if (!settled) {
        settled = true;
        reject(new Error('WebSocket error'));
      }
    };
    socket.onclose = () => {
      if (!settled) {
        settled = true;
        reject(new Error('WebSocket stream ended'));
      }
    };
  });
}
