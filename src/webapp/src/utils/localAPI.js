import { localAPIBase } from './apiBase';

import { privateHeaders } from './privateProjects';

export async function localAPI(route, body) {
  const options = body === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...privateHeaders(body.name) },
    body: JSON.stringify(body),
  };
  const response = await fetch(`${localAPIBase()}/api/${route}`, options);
  const data = await response.json();
  if (!response.ok) {
    const error = data.error || (data['unsaved changes'] === 357
      ? 'Save or discard your local changes before continuing.'
      : `Bonafile API returned ${response.status}.`);
    throw new Error(error);
  }
  return data;
}
