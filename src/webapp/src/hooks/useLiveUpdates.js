import { useEffect, useRef } from 'react';
import { liveEventsURL } from '../utils/apiBase';
import { LIVE_UPDATE_INITIAL_BACKOFF_MS, LIVE_UPDATE_MAX_BACKOFF_MS } from '../utils/constants';

const contractEvents = [
  'BranchCreated', 'RepositoryForked', 'CommitProposed', 'CommitAccepted',
  'MergeProposed', 'MergeAccepted', 'ReviewVote', 'NewChangeIsMadeToProject',
  'NewChangeProposalCreated', 'NewVoteForChangeProposal', 'ProjectWentBack',
  'TokensDisributed',
];

export default function useLiveUpdates(name, contract, onChange) {
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;

  useEffect(() => {
    let stopped = false;
    let reconnectTimer;
    let reconnectDelay = LIVE_UPDATE_INITIAL_BACKOFF_MS;
    let socket;
    const repositoryName = name.split('@')[0].toLowerCase();
    const isRelatedProject = value => {
      const candidate = value.toLowerCase();
      return candidate === name.toLowerCase() || candidate === repositoryName || candidate.startsWith(`${repositoryName}@`);
    };

    const notify = event => {
      if (!event?.name || isRelatedProject(event.name)) {
        onChangeRef.current(event);
      }
    };

    const connect = () => {
      if (stopped) return;
      socket = new WebSocket(liveEventsURL());
      socket.onopen = () => { reconnectDelay = LIVE_UPDATE_INITIAL_BACKOFF_MS; };
      socket.onmessage = message => {
        try { notify(JSON.parse(message.data)); } catch (_) { /* Ignore malformed events. */ }
      };
      socket.onclose = () => {
        if (stopped) return;
        reconnectTimer = window.setTimeout(connect, reconnectDelay);
        reconnectDelay = Math.min(reconnectDelay * 2, LIVE_UPDATE_MAX_BACKOFF_MS);
      };
      socket.onerror = () => socket.close();
    };

    connect();

    const listeners = [];
    if (contract?.on) {
      for (const eventName of contractEvents) {
        const listener = (...args) => {
          const values = args.filter(value => typeof value === 'string');
          if (values.some(isRelatedProject)) {
            notify({ type: 'contract', name, resource: eventName });
          }
        };
        try {
          contract.on(eventName, listener);
          listeners.push([eventName, listener]);
        } catch (_) { /* This contract deployment may not expose newer events. */ }
      }
    }

    return () => {
      stopped = true;
      window.clearTimeout(reconnectTimer);
      if (socket) {
        socket.onclose = null;
        socket.close();
      }
      for (const [eventName, listener] of listeners) {
        contract.off?.(eventName, listener);
        if (!contract.off) contract.removeListener?.(eventName, listener);
      }
    };
  }, [name, contract]);
}
