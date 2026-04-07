export type TransportMode = 'sse' | 'ws';

export interface Part {
  type: string;
  text?: string;
  data?: Record<string, unknown>;
}

export interface MessageState {
  id: string;
  clientMessageId?: string;
  role: 'user' | 'assistant' | 'system' | 'tool';
  parts?: Part[];
  blockIds?: string[];
  status: 'pending' | 'sent' | 'streaming' | 'completed' | 'failed' | 'incomplete';
  runId?: string;
  createdAt?: string;
}

export interface RunErrorState {
  code: string;
  message: string;
}

export interface RunState {
  id: string;
  conversationId: string;
  userMessageId: string;
  assistantMessageId?: string;
  status: 'queued' | 'running' | 'cancelling' | 'cancelled' | 'completed' | 'failed';
  error?: RunErrorState;
  createdAt?: string;
  updatedAt?: string;
}

export interface BlockState {
  id: string;
  kind: 'text' | 'ui' | 'parsed';
  messageId: string;
  name?: string;
  text?: string;
  props?: Record<string, unknown>;
  done?: boolean;
  committed?: boolean;
}

export interface ConversationState {
  id: string;
  lastSeq: number;
  messageOrder: string[];
  messagesById: Record<string, MessageState>;
  runsById: Record<string, RunState>;
  blocksById: Record<string, BlockState>;
  optimisticByClientMessageId: Record<string, string>;
}

export interface TransportState {
  status: 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'disconnected';
  mode: TransportMode;
  retryCount: number;
  error?: string;
}

export interface ChatState {
  conversations: Record<string, ConversationState>;
  transport: Record<string, TransportState>;
}

export interface EventEnvelope {
  id: string;
  seq: number;
  time: string;
  conversationId: string;
  runId?: string;
  messageId?: string;
  type: string;
  name?: string;
  target?: string;
  contentType?: string;
  done?: boolean;
  meta?: Record<string, unknown>;
  data?: unknown;
}

export interface ConversationSnapshot {
  id: string;
  lastSeq: number;
  messageOrder: string[];
  messagesById: Record<string, MessageState>;
  runsById: Record<string, RunState>;
  blocksById: Record<string, BlockState>;
}
