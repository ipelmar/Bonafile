import { id } from 'ethers';
import { useEffect, useRef } from 'react';
import { liveEventsURL } from '../utils/apiBase';
import { LIVE_UPDATE_INITIAL_BACKOFF_MS, LIVE_UPDATE_MAX_BACKOFF_MS } from '../utils/constants';

const contractEvents = [
  'BranchCreated', 'RepositoryForked', 'CommitProposed', 'CommitAccepted',
  'RebaseProposed', 'RebaseAccepted', 'MergeProposed', 'MergeAccepted', 'ReviewVote', 'NewChangeIsMadeToProject',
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
    const topics = new Set([id(name), id(name.split('@')[0])]);
    const repositoryName = name.split('@')[0].toLowerCase();
    const isRelatedProject = value => {
      const candidate = value.toLowerCase();
      return candidate === name.toLowerCase() || candidate === repositoryName || candidate.startsWith(`${repositoryName}@`);
    };

    const notify = event => {
      if (stopped) return;
      if (!name || !event?.name || isRelatedProject(event.name)) {
        onChangeRef.current(event);
      }
    };

    const connect = () => {
      if (stopped) return;
      socket = new WebSocket(liveEventsURL());
      socket.onopen = () => {
        if (reconnectTimer !== undefined) notify({ type: 'reconnected', name });
        reconnectDelay = LIVE_UPDATE_INITIAL_BACKOFF_MS;
      };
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
    const unsubscribe = async (event, listener) => {
      try {
        const remove = contract.off || contract.removeListener;
        await remove?.call(contract, event, listener);
      } catch { /* The wallet provider may already be disconnected. */ }
    };
    const subscribe = async eventName => {
      const listener = (...args) => {
        // Ethers represents indexed Solidity strings as Indexed objects.
        const related = args.some(value => typeof value === 'string'
          ? isRelatedProject(value)
          : topics.has(value?.hash));
        if (related || eventName === 'TokensDisributed') {
          notify({ type: 'contract', name, resource: eventName });
        }
      };
      try {
        await contract.on(eventName, listener);
      } catch { return; } // Older deployments can lack these events.
      if (stopped) await unsubscribe(eventName, listener);
      else listeners.push([eventName, listener]);
    };
    if (contract?.on) contractEvents.forEach(subscribe);

    return () => {
      stopped = true;
      window.clearTimeout(reconnectTimer);
      if (socket) {
        socket.onclose = null;
        socket.close();
      }
      for (const [event, listener] of listeners) unsubscribe(event, listener);
    };
  }, [name, contract]);
}
