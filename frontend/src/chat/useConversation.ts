import { useEffect, useMemo, useRef, useState } from 'react';
import { useAppDispatch, useAppSelector, useAppStore } from '../app/store';
import { cancelRun, getConversation, postMessage } from './api';
import {
  addOptimisticMessage,
  hydrateConversation,
  markOptimisticMessageFailed,
  markRunCancelRequested,
  receiveEvent,
  setTransportState,
} from './chatSlice';
import { streamConversationSSE, StreamOptions } from './sse';
import { streamConversationWebSocket } from './websocket';
import { EventEnvelope, MessageState, Part, TransportMode } from './types';

function makeId() {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function sleep(ms: number) {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

type BroadcastPayload =
  | { kind: 'optimistic-message'; sourceTabId: string; conversationId: string; message: MessageState }
  | { kind: 'server-event'; sourceTabId: string; conversationId: string; event: EventEnvelope };

const storageConversationKey = 'llm-chat-reference:conversationId';
const storageTransportKey = 'llm-chat-reference:transport';

export function useConversation(baseUrl: string, conversationId: string, mode: TransportMode) {
  const dispatch = useAppDispatch();
  const store = useAppStore();
  const conversation = useAppSelector((state) => state.chat.conversations[conversationId]);
  const transport = useAppSelector((state) => state.chat.transport[conversationId]);
  const [hydrated, setHydrated] = useState(false);
  const tabIdRef = useRef(makeId());
  const broadcastRef = useRef<BroadcastChannel | null>(null);
  const disconnectNextRef = useRef<number | undefined>(undefined);

  useEffect(() => {
    if (typeof BroadcastChannel === 'undefined') return;
    const channel = new BroadcastChannel(`llm-chat-reference:${conversationId}`);
    broadcastRef.current = channel;
    channel.onmessage = (message) => {
      const payload = message.data as BroadcastPayload;
      if (payload.sourceTabId === tabIdRef.current) return;
      if (payload.kind === 'optimistic-message') {
        dispatch(addOptimisticMessage({ conversationId: payload.conversationId, message: payload.message }));
      }
      if (payload.kind === 'server-event') {
        dispatch(receiveEvent({ conversationId: payload.conversationId, event: payload.event }));
      }
    };
    return () => {
      channel.close();
      broadcastRef.current = null;
    };
  }, [conversationId, dispatch]);

  useEffect(() => {
    let active = true;
    setHydrated(false);
    dispatch(setTransportState({ conversationId, status: 'connecting', mode, retryCount: 0 }));
    getConversation(baseUrl, conversationId)
      .then((result) => {
        if (!active) return;
        dispatch(hydrateConversation(result.conversation));
        setHydrated(true);
      })
      .catch((error) => {
        if (!active) return;
        dispatch(setTransportState({ conversationId, status: 'disconnected', mode, retryCount: 0, error: error instanceof Error ? error.message : String(error) }));
      });
    return () => {
      active = false;
    };
  }, [baseUrl, conversationId, dispatch, mode]);

  useEffect(() => {
    if (!hydrated) return;
    let cancelled = false;
    const abortController = new AbortController();
    const streamFn = mode === 'ws' ? streamConversationWebSocket : streamConversationSSE;

    async function loop() {
      let retryCount = 0;
      while (!cancelled && !abortController.signal.aborted) {
        const closeAfter = disconnectNextRef.current;
        disconnectNextRef.current = undefined;
        const afterSeq = store.getState().chat.conversations[conversationId]?.lastSeq ?? 0;
        try {
          dispatch(setTransportState({ conversationId, status: retryCount === 0 ? 'connecting' : 'reconnecting', mode, retryCount }));
          const options: StreamOptions = {
            baseUrl,
            conversationId,
            afterSeq,
            closeAfter,
            signal: abortController.signal,
            onOpen: () => dispatch(setTransportState({ conversationId, status: 'connected', mode, retryCount })),
            onEvent: (event) => {
              dispatch(receiveEvent({ conversationId, event }));
              broadcastRef.current?.postMessage({ kind: 'server-event', sourceTabId: tabIdRef.current, conversationId, event } satisfies BroadcastPayload);
            },
          };
          await streamFn(options);
          if (!abortController.signal.aborted) {
            throw new Error(`${mode.toUpperCase()} stream ended`);
          }
        } catch (error) {
          if (abortController.signal.aborted || cancelled) {
            break;
          }
          retryCount += 1;
          dispatch(
            setTransportState({
              conversationId,
              status: 'reconnecting',
              mode,
              retryCount,
              error: error instanceof Error ? error.message : String(error),
            }),
          );
          await sleep(Math.min(3000, 250 * 2 ** (retryCount - 1)));
        }
      }
      dispatch(setTransportState({ conversationId, status: 'disconnected', mode, retryCount: 0 }));
    }

    loop();
    return () => {
      cancelled = true;
      abortController.abort();
    };
  }, [baseUrl, conversationId, dispatch, hydrated, mode, store]);

  const api = useMemo(
    () => ({
      async sendMessage(text: string) {
        const clientMessageId = makeId();
        const optimistic: MessageState = {
          id: `optimistic:${clientMessageId}`,
          clientMessageId,
          role: 'user',
          parts: [{ type: 'text', text }],
          status: 'pending',
          createdAt: new Date().toISOString(),
        };
        dispatch(addOptimisticMessage({ conversationId, message: optimistic }));
        broadcastRef.current?.postMessage({ kind: 'optimistic-message', sourceTabId: tabIdRef.current, conversationId, message: optimistic } satisfies BroadcastPayload);
        try {
          await postMessage(baseUrl, conversationId, clientMessageId, [{ type: 'text', text } satisfies Part]);
        } catch (error) {
          dispatch(markOptimisticMessageFailed({ conversationId, clientMessageId }));
          throw error;
        }
      },
      async cancelRun(runId: string) {
        dispatch(markRunCancelRequested({ conversationId, runId }));
        await cancelRun(baseUrl, runId);
      },
      disconnectNext(count = 6) {
        disconnectNextRef.current = count;
      },
      persistConversationId() {
        localStorage.setItem(storageConversationKey, conversationId);
      },
      persistTransportMode() {
        localStorage.setItem(storageTransportKey, mode);
      },
    }),
    [baseUrl, conversationId, dispatch, mode],
  );

  return {
    conversation,
    transport,
    hydrated,
    ...api,
  };
}

export const persistentKeys = {
  storageConversationKey,
  storageTransportKey,
};
