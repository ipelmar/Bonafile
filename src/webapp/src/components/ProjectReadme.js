import React, { useEffect, useState } from 'react';
import Markdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { localAPIBase } from '../utils/apiBase';
import { privateHeaders } from '../utils/privateProjects';

export function rootReadme(files, directories) {
  const folders = new Set(directories);
  const candidates = files.filter(name => !folders.has(name));
  for (const pattern of [/^readme\.md$/i, /^readme\.markdown$/i, /^readme$/i, /^readme\.txt$/i]) {
    const match = candidates.find(name => pattern.test(name));
    if (match) return match;
  }
}

export function revisionFileURL(name, changes) {
  const query = new URLSearchParams({ file_name: name });
  changes.forEach(cid => query.append('change', cid));
  return `${localAPIBase()}/api/file_preview?${query}`;
}

function RepositoryImage({ url, projectName, alt }) {
  const [source, setSource] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    let objectURL;
    fetch(url, { headers: privateHeaders(projectName), signal: controller.signal })
      .then(async response => {
        if (!response.ok || !response.headers.get('content-type')?.startsWith('image/')) return;
        const blob = await response.blob();
        if (!controller.signal.aborted) {
          objectURL = URL.createObjectURL(blob);
          setSource(objectURL);
        }
      }).catch(() => {});
    return () => {
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [url, projectName]);
  return source ? <img src={source} alt={alt} /> : <span>{alt}</span>;
}

export default function ProjectReadme({ readme, files, projectName, onOpenFile }) {
  const byPath = new Map(files.map(name => [name.replaceAll('\\', '/'), name]));
  function repositoryFile(href) {
    if (!href || /^(?:[a-z][\w+.-]*:|\/\/|#)/i.test(href)) return;
    try {
      const path = new URL(href, 'https://repository.invalid/').pathname;
      return byPath.get(decodeURIComponent(path.slice(1)));
    } catch { return undefined; }
  }
  return <section className="worktree-panel project-readme" aria-label="Repository README">
    <header>{readme.name}</header>
    {readme.error ? <p role="status">README unavailable.</p> :
      <Markdown remarkPlugins={[remarkGfm]} skipHtml components={{
        a: ({ href, children }) => {
          const file = repositoryFile(href);
          if (file) return <button className="readme-link" onClick={() => onOpenFile(file)}>{children}</button>;
          return /^(https?:\/\/|mailto:)/i.test(href) ? <a href={href}>{children}</a> : <span>{children}</span>;
        },
        img: ({ src, alt }) => {
          const file = repositoryFile(src);
          if (file) {
            const url = revisionFileURL(file, readme.changes);
            return <RepositoryImage key={url} url={url} projectName={projectName} alt={alt || file} />;
          }
          return /^https?:\/\//i.test(src) ? <img loading="lazy" referrerPolicy="no-referrer" src={src} alt={alt || ''} /> : <span>{alt}</span>;
        }
      }}>{readme.text}</Markdown>}
  </section>;
}
