import { FormEvent, useEffect, useMemo, useState } from 'react';
import { createConversation } from './chat/api';
import { persistentKeys, useConversation } from './chat/useConversation';
import { BlockState, MessageState, RunState, TransportMode } from './chat/types';
import { useAppSelector } from './app/store';

const defaultBaseUrl = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8080';

function ProductGrid({ block }: { block: BlockState }) {
  const title = String(block.props?.title ?? 'Embedded UI');
  const loading = Boolean(block.props?.loading);
  const items = Array.isArray(block.props?.items) ? (block.props?.items as Array<Record<string, unknown>>) : [];
  return (
    <div className="ui-card">
      <div className="ui-title">{title}</div>
      <div className="ui-grid">
        {items.map((item) => (
          <div key={String(item.id ?? item.title)} className="ui-item">
            <div className="ui-item-title">{String(item.title ?? 'Item')}</div>
            <div className="ui-item-subtitle">{String(item.subtitle ?? '')}</div>
          </div>
        ))}
      </div>
      {loading ? <div className="ui-status">Loading…</div> : <div className="ui-status">Committed</div>}
    </div>
  );
}

function Followups({ block }: { block: BlockState }) {
  const title = String(block.props?.title ?? 'Parsed content');
  const items = Array.isArray(block.props?.items) ? (block.props?.items as unknown[]) : [];
  return (
    <div className="parsed-card">
      <div className="parsed-title">{title}</div>
      <ul>
        {items.map((item) => (
          <li key={String(item)}>{String(item)}</li>
        ))}
      </ul>
    </div>
  );
}

function renderBlock(block: BlockState) {
  if (block.kind === 'text') {
    return <pre className="text-block">{block.text}</pre>;
  }
  if (block.kind === 'ui' && block.name === 'product-grid@v1') {
    return <ProductGrid block={block} />;
  }
  if (block.kind === 'parsed' && block.name === 'followups@v1') {
    return <Followups block={block} />;
  }
  return <pre className="text-block">{JSON.stringify(block.props ?? {}, null, 2)}</pre>;
}

function MessageView({ message, blocks }: { message: MessageState; blocks: BlockState[] }) {
  if (message.role === 'user') {
    const text = (message.parts ?? []).map((part) => part.text ?? '').join('');
    return (
      <div className="message user">
        <div className="message-header">User · {message.status}</div>
        <div className="bubble">{text}</div>
      </div>
    );
  }
  return (
    <div className="message assistant">
      <div className="message-header">Assistant · {message.status}</div>
      <div className="bubble bubble-assistant">
        {blocks.map((block) => (
          <div key={block.id} className="block">
            {renderBlock(block)}
          </div>
        ))}
      </div>
    </div>
  );
}

function RunList({ runs, onCancel }: { runs: RunState[]; onCancel: (runId: string) => Promise<void> }) {
  return (
    <div className="panel">
      <div className="panel-title">Runs</div>
      {runs.length === 0 ? <div className="panel-empty">No runs yet.</div> : null}
      {runs.map((run) => {
        const canCancel = run.status === 'queued' || run.status === 'running' || run.status === 'cancelling';
        return (
          <div key={run.id} className="run-row">
            <div>
              <div className="run-id">{run.id}</div>
              <div className={`run-status status-${run.status}`}>{run.status}</div>
              {run.error ? <div className="run-error">{run.error.message}</div> : null}
            </div>
            {canCancel ? (
              <button className="secondary-button" onClick={() => void onCancel(run.id)}>
                Cancel
              </button>
            ) : null}
          </div>
        );
      })}
    </div>
  );
}

function ConversationScreen({ baseUrl, conversationId, mode, onModeChange }: { baseUrl: string; conversationId: string; mode: TransportMode; onModeChange: (mode: TransportMode) => void }) {
  const { conversation, transport, hydrated, sendMessage, cancelRun, disconnectNext } = useConversation(baseUrl, conversationId, mode);
  const [input, setInput] = useState('');
  const [showState, setShowState] = useState(false);

  const messages = useMemo(() => {
    if (!conversation) return [];
    return conversation.messageOrder.map((messageId) => {
      const message = conversation.messagesById[messageId];
      const blocks = (message?.blockIds ?? []).map((blockId) => conversation.blocksById[blockId]).filter(Boolean) as BlockState[];
      return { message, blocks };
    }).filter((entry) => Boolean(entry.message));
  }, [conversation]);

  const runs = useMemo(() => {
    if (!conversation) return [];
    return (Object.values(conversation.runsById) as RunState[]).sort((a, b) => String(a.createdAt ?? '').localeCompare(String(b.createdAt ?? '')));
  }, [conversation]);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    const trimmed = input.trim();
    if (!trimmed) return;
    setInput('');
    await sendMessage(trimmed);
  }

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="panel">
          <div className="panel-title">Conversation</div>
          <div className="mono">{conversationId}</div>
          <div className="transport-line">
            <span className={`transport-pill transport-${transport?.status ?? 'idle'}`}>{transport?.status ?? 'idle'}</span>
            <span className="transport-meta">mode: {transport?.mode ?? mode}</span>
            <span className="transport-meta">seq: {conversation?.lastSeq ?? 0}</span>
          </div>
          {transport?.error ? <div className="error-text">{transport.error}</div> : null}
          <div className="button-row">
            <button className={mode === 'sse' ? 'primary-button' : 'secondary-button'} onClick={() => onModeChange('sse')}>SSE</button>
            <button className={mode === 'ws' ? 'primary-button' : 'secondary-button'} onClick={() => onModeChange('ws')}>WebSocket</button>
          </div>
          <button className="secondary-button wide-button" onClick={() => disconnectNext()}>Disconnect next stream</button>
          <div className="hint">Use <code>[fail]</code> in a prompt to force a mock run failure.</div>
          <div className="hint">Open the same conversation in multiple tabs to test BroadcastChannel optimistic sync.</div>
        </div>
        <RunList runs={runs} onCancel={cancelRun} />
        <div className="panel">
          <button className="secondary-button wide-button" onClick={() => setShowState((value) => !value)}>
            {showState ? 'Hide' : 'Show'} reducer state
          </button>
          {showState ? <pre className="state-dump">{JSON.stringify(conversation, null, 2)}</pre> : null}
        </div>
      </aside>
      <main className="main">
        <div className="messages">
          {!hydrated ? <div className="loading-banner">Hydrating conversation…</div> : null}
          {messages.map(({ message, blocks }) => (
            <MessageView key={message!.id} message={message!} blocks={blocks} />
          ))}
        </div>
        <form className="composer" onSubmit={handleSubmit}>
          <textarea
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder="Type a message. Send two quickly to test queued runs."
            rows={4}
          />
          <div className="composer-actions">
            <div className="hint">Backend: {baseUrl}</div>
            <button className="primary-button" type="submit">Send</button>
          </div>
        </form>
      </main>
    </div>
  );
}

export default function App() {
  const [baseUrl, setBaseUrl] = useState(defaultBaseUrl);
  const [conversationId, setConversationId] = useState<string | null>(() => localStorage.getItem(persistentKeys.storageConversationKey));
  const [mode, setMode] = useState<TransportMode>(() => (localStorage.getItem(persistentKeys.storageTransportKey) as TransportMode | null) ?? 'sse');
  const transport = useAppSelector((state) => (conversationId ? state.chat.transport[conversationId] : undefined));
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    if (conversationId) return;
    let active = true;
    setCreating(true);
    createConversation(baseUrl)
      .then((id) => {
        if (!active) return;
        localStorage.setItem(persistentKeys.storageConversationKey, id);
        setConversationId(id);
      })
      .finally(() => {
        if (active) setCreating(false);
      });
    return () => {
      active = false;
    };
  }, [baseUrl, conversationId]);

  async function handleNewConversation() {
    setCreating(true);
    const id = await createConversation(baseUrl);
    localStorage.setItem(persistentKeys.storageConversationKey, id);
    setConversationId(id);
    setCreating(false);
  }

  function handleModeChange(nextMode: TransportMode) {
    localStorage.setItem(persistentKeys.storageTransportKey, nextMode);
    setMode(nextMode);
  }

  return (
    <div className="app-root">
      <header className="topbar">
        <div>
          <div className="title">LLM chat reference implementation</div>
          <div className="subtitle">Go backend, React + Redux frontend, mock LLM, resumable SSE and WebSocket streams.</div>
        </div>
        <div className="topbar-controls">
          <input value={baseUrl} onChange={(event) => setBaseUrl(event.target.value)} className="base-url" aria-label="backend URL" />
          <button className="secondary-button" onClick={() => void handleNewConversation()} disabled={creating}>New conversation</button>
          <span className={`transport-pill transport-${transport?.status ?? 'idle'}`}>{transport?.status ?? 'idle'}</span>
        </div>
      </header>
      {conversationId ? <ConversationScreen baseUrl={baseUrl} conversationId={conversationId} mode={mode} onModeChange={handleModeChange} /> : <div className="loading-banner">Creating conversation…</div>}
    </div>
  );
}
