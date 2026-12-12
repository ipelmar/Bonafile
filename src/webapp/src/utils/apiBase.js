import { DEFAULT_LOCAL_API_BASE } from './constants';

const configuredBase = (import.meta.env.VITE_API_BASE || '').replace(/\/$/, '');

export function localAPIBase() {
  if (configuredBase) return configuredBase;
  const hostname = window.location.hostname.toLowerCase();
  if (['localhost', '127.0.0.1', '::1', '[::1]'].includes(hostname)) return '';
  return DEFAULT_LOCAL_API_BASE;
}

export function liveEventsURL() {
  const endpoint = new URL(`${localAPIBase()}/api/events`, window.location.href);
  endpoint.protocol = endpoint.protocol === 'https:' ? 'wss:' : 'ws:';
  return endpoint.toString();
}
