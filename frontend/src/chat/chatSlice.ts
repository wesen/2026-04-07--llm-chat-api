import { PayloadAction, createSlice } from '@reduxjs/toolkit';
import {
  BlockState,
  ChatState,
  ConversationSnapshot,
  ConversationState,
  EventEnvelope,
  MessageState,
  RunState,
  TransportMode,
} from './types';

const initialState: ChatState = {
  conversations: {},
  transport: {},
};

function emptyConversation(id: string): ConversationState {
  return {
    id,
    lastSeq: 0,
    messageOrder: [],
    messagesById: {},
    runsById: {},
    blocksById: {},
    optimisticByClientMessageId: {},
  };
}

function deepClone<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T;
}

function deepMerge(target: Record<string, unknown>, patch: Record<string, unknown>) {
  Object.entries(patch).forEach(([key, value]) => {
    if (value === null) {
      delete target[key];
      return;
    }
    if (Array.isArray(value)) {
      target[key] = deepClone(value);
      return;
    }
    if (typeof value === 'object' && value !== null) {
      const existing = target[key];
      if (typeof existing === 'object' && existing !== null && !Array.isArray(existing)) {
        deepMerge(existing as Record<string, unknown>, value as Record<string, unknown>);
      } else {
        target[key] = deepClone(value);
      }
      return;
    }
    target[key] = value;
  });
}

function ensureConversation(state: ChatState, conversationId: string): ConversationState {
  const existing = state.conversations[conversationId];
  if (existing) {
    return existing;
  }
  const created = emptyConversation(conversationId);
  state.conversations[conversationId] = created;
  return created;
}

function ensureTransport(state: ChatState, conversationId: string) {
  if (!state.transport[conversationId]) {
    state.transport[conversationId] = {
      status: 'idle',
      mode: 'sse',
      retryCount: 0,
    };
  }
  return state.transport[conversationId];
}

function mergeMessage(conversation: ConversationState, incoming: MessageState) {
  if (incoming.clientMessageId) {
    const optimisticId = conversation.optimisticByClientMessageId[incoming.clientMessageId];
    if (optimisticId && optimisticId !== incoming.id) {
      const oldMessage = conversation.messagesById[optimisticId];
      if (oldMessage) {
        delete conversation.messagesById[optimisticId];
        conversation.messageOrder = conversation.messageOrder.map((id) => (id === optimisticId ? incoming.id : id));
      }
      delete conversation.optimisticByClientMessageId[incoming.clientMessageId];
    }
  }

  const existing = conversation.messagesById[incoming.id];
  if (!existing) {
    conversation.messagesById[incoming.id] = {
      ...incoming,
      parts: incoming.parts ? deepClone(incoming.parts) : [],
      blockIds: incoming.blockIds ? [...incoming.blockIds] : [],
    };
    if (!conversation.messageOrder.includes(incoming.id)) {
      conversation.messageOrder.push(incoming.id);
    }
    return;
  }

  if (incoming.clientMessageId) existing.clientMessageId = incoming.clientMessageId;
  if (incoming.role) existing.role = incoming.role;
  if (incoming.parts && incoming.parts.length > 0) existing.parts = deepClone(incoming.parts);
  if (incoming.status) existing.status = incoming.status;
  if (incoming.runId) existing.runId = incoming.runId;
  if (incoming.createdAt) existing.createdAt = incoming.createdAt;
  if (incoming.blockIds && incoming.blockIds.length > 0) existing.blockIds = [...incoming.blockIds];
}

function mergeRun(conversation: ConversationState, incoming: RunState) {
  const existing = conversation.runsById[incoming.id];
  if (!existing) {
    conversation.runsById[incoming.id] = deepClone(incoming);
    return;
  }
  if (incoming.conversationId) existing.conversationId = incoming.conversationId;
  if (incoming.userMessageId) existing.userMessageId = incoming.userMessageId;
  if (incoming.assistantMessageId) existing.assistantMessageId = incoming.assistantMessageId;
  if (incoming.status) existing.status = incoming.status;
  if (incoming.error) existing.error = deepClone(incoming.error);
  if (incoming.createdAt) existing.createdAt = incoming.createdAt;
  if (incoming.updatedAt) existing.updatedAt = incoming.updatedAt;
}

function ensureBlock(conversation: ConversationState, blockId: string, kind: BlockState['kind'], messageId: string, name?: string): BlockState {
  let block = conversation.blocksById[blockId];
  if (!block) {
    block = { id: blockId, kind, messageId, name, props: {} };
    conversation.blocksById[blockId] = block;
  }
  if (!block.kind) block.kind = kind;
  if (!block.messageId) block.messageId = messageId;
  if (name && !block.name) block.name = name;
  return block;
}

function ensureMessageBlock(conversation: ConversationState, messageId: string | undefined, blockId: string | undefined) {
  if (!messageId || !blockId) return;
  const message = conversation.messagesById[messageId];
  if (!message) return;
  if (!message.blockIds) message.blockIds = [];
  if (!message.blockIds.includes(blockId)) {
    message.blockIds.push(blockId);
  }
}

const chatSlice = createSlice({
  name: 'chat',
  initialState,
  reducers: {
    hydrateConversation(state, action: PayloadAction<ConversationSnapshot>) {
      const snapshot = action.payload;
      state.conversations[snapshot.id] = {
        ...deepClone(snapshot),
        optimisticByClientMessageId: state.conversations[snapshot.id]?.optimisticByClientMessageId ?? {},
      };
      ensureTransport(state, snapshot.id);
    },
    addOptimisticMessage(state, action: PayloadAction<{ conversationId: string; message: MessageState }>) {
      const { conversationId, message } = action.payload;
      const conversation = ensureConversation(state, conversationId);
      conversation.messagesById[message.id] = deepClone(message);
      if (!conversation.messageOrder.includes(message.id)) {
        conversation.messageOrder.push(message.id);
      }
      if (message.clientMessageId) {
        conversation.optimisticByClientMessageId[message.clientMessageId] = message.id;
      }
    },
    markOptimisticMessageFailed(state, action: PayloadAction<{ conversationId: string; clientMessageId: string }>) {
      const { conversationId, clientMessageId } = action.payload;
      const conversation = ensureConversation(state, conversationId);
      const messageId = conversation.optimisticByClientMessageId[clientMessageId];
      if (!messageId) return;
      const message = conversation.messagesById[messageId];
      if (message) {
        message.status = 'failed';
      }
    },
    markRunCancelRequested(state, action: PayloadAction<{ conversationId: string; runId: string }>) {
      const { conversationId, runId } = action.payload;
      const conversation = ensureConversation(state, conversationId);
      const run = conversation.runsById[runId];
      if (run && (run.status === 'queued' || run.status === 'running')) {
        run.status = 'cancelling';
      }
    },
    setTransportState(
      state,
      action: PayloadAction<{ conversationId: string; status: 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'disconnected'; mode?: TransportMode; retryCount?: number; error?: string }>,
    ) {
      const transport = ensureTransport(state, action.payload.conversationId);
      transport.status = action.payload.status;
      if (action.payload.mode) transport.mode = action.payload.mode;
      if (typeof action.payload.retryCount === 'number') transport.retryCount = action.payload.retryCount;
      transport.error = action.payload.error;
    },
    receiveEvent(state, action: PayloadAction<{ conversationId: string; event: EventEnvelope }>) {
      const { conversationId, event } = action.payload;
      const conversation = ensureConversation(state, conversationId);
      if (event.seq <= conversation.lastSeq) {
        return;
      }
      conversation.lastSeq = event.seq;

      switch (event.type) {
        case 'message.accepted':
        case 'message.started':
        case 'message.completed':
        case 'message.incomplete': {
          const message = (event.data as { message?: MessageState } | undefined)?.message;
          if (message) mergeMessage(conversation, message);
          break;
        }
        case 'run.queued':
        case 'run.started':
        case 'run.cancellation_requested':
        case 'run.cancelling':
        case 'run.cancelled':
        case 'run.completed':
        case 'run.failed': {
          const run = (event.data as { run?: RunState } | undefined)?.run;
          if (run) mergeRun(conversation, run);
          break;
        }
        case 'text.delta': {
          const delta = event.data as { text?: string } | undefined;
          const block = ensureBlock(conversation, event.target ?? 'text', 'text', event.messageId ?? '', event.name);
          block.text = `${block.text ?? ''}${delta?.text ?? ''}`;
          ensureMessageBlock(conversation, event.messageId, event.target);
          const message = event.messageId ? conversation.messagesById[event.messageId] : undefined;
          if (message && message.role === 'assistant') message.status = 'streaming';
          break;
        }
        case 'text.end': {
          const block = ensureBlock(conversation, event.target ?? 'text', 'text', event.messageId ?? '', event.name);
          block.done = true;
          ensureMessageBlock(conversation, event.messageId, event.target);
          break;
        }
        case 'ui.mount': {
          const block = ensureBlock(conversation, event.target ?? 'ui', 'ui', event.messageId ?? '', event.name);
          block.props = deepClone((event.data as Record<string, unknown> | undefined) ?? {});
          ensureMessageBlock(conversation, event.messageId, event.target);
          break;
        }
        case 'ui.patch': {
          const block = ensureBlock(conversation, event.target ?? 'ui', 'ui', event.messageId ?? '', event.name);
          if (!block.props) block.props = {};
          deepMerge(block.props, (event.data as Record<string, unknown> | undefined) ?? {});
          ensureMessageBlock(conversation, event.messageId, event.target);
          break;
        }
        case 'ui.commit': {
          const block = ensureBlock(conversation, event.target ?? 'ui', 'ui', event.messageId ?? '', event.name);
          block.committed = true;
          ensureMessageBlock(conversation, event.messageId, event.target);
          break;
        }
        case 'parsed.delta': {
          const block = ensureBlock(conversation, event.target ?? 'parsed', 'parsed', event.messageId ?? '', event.name);
          if (!block.props) block.props = {};
          deepMerge(block.props, (event.data as Record<string, unknown> | undefined) ?? {});
          ensureMessageBlock(conversation, event.messageId, event.target);
          break;
        }
        default:
          break;
      }
    },
  },
});

export const {
  addOptimisticMessage,
  hydrateConversation,
  markOptimisticMessageFailed,
  markRunCancelRequested,
  receiveEvent,
  setTransportState,
} = chatSlice.actions;

export default chatSlice.reducer;
