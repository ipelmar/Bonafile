import React from 'react';
import { PrismLight as SyntaxHighlighter } from 'react-syntax-highlighter';
import javascript from 'react-syntax-highlighter/dist/esm/languages/prism/javascript';
import typescript from 'react-syntax-highlighter/dist/esm/languages/prism/typescript';
import jsx from 'react-syntax-highlighter/dist/esm/languages/prism/jsx';
import tsx from 'react-syntax-highlighter/dist/esm/languages/prism/tsx';
import json from 'react-syntax-highlighter/dist/esm/languages/prism/json';
import css from 'react-syntax-highlighter/dist/esm/languages/prism/css';
import markup from 'react-syntax-highlighter/dist/esm/languages/prism/markup';
import bash from 'react-syntax-highlighter/dist/esm/languages/prism/bash';
import go from 'react-syntax-highlighter/dist/esm/languages/prism/go';
import python from 'react-syntax-highlighter/dist/esm/languages/prism/python';
import rust from 'react-syntax-highlighter/dist/esm/languages/prism/rust';
import solidity from 'react-syntax-highlighter/dist/esm/languages/prism/solidity';
import yaml from 'react-syntax-highlighter/dist/esm/languages/prism/yaml';
import toml from 'react-syntax-highlighter/dist/esm/languages/prism/toml';
import markdown from 'react-syntax-highlighter/dist/esm/languages/prism/markdown';
import diff from 'react-syntax-highlighter/dist/esm/languages/prism/diff';

[
  ['javascript', javascript], ['typescript', typescript], ['jsx', jsx], ['tsx', tsx],
  ['json', json], ['css', css], ['markup', markup], ['bash', bash], ['go', go],
  ['python', python], ['rust', rust], ['solidity', solidity], ['yaml', yaml],
  ['toml', toml], ['markdown', markdown], ['diff', diff],
].forEach(([name, grammar]) => SyntaxHighlighter.registerLanguage(name, grammar));

const languagesByExtension = {
  css: 'css', diff: 'diff', go: 'go', html: 'markup', htm: 'markup',
  js: 'javascript', jsx: 'jsx', json: 'json', md: 'markdown', mdx: 'markdown',
  mjs: 'javascript', mts: 'typescript', patch: 'diff', py: 'python', rs: 'rust',
  sh: 'bash', sol: 'solidity', svg: 'markup', toml: 'toml', ts: 'typescript',
  tsx: 'tsx', txt: undefined, xml: 'markup', yaml: 'yaml', yml: 'yaml',
};

function languageForFile(filename = '') {
  const extension = filename.split(/[./\\]/).pop()?.toLowerCase() || '';
  return languagesByExtension[extension];
}

const theme = {
  'code[class*="language-"]': { color: '#d4d8cf', background: 'transparent', fontFamily: 'var(--font-code)' },
  'pre[class*="language-"]': { color: '#d4d8cf', background: 'transparent' },
  comment: { color: '#819084', fontStyle: 'italic' },
  prolog: { color: '#819084' },
  doctype: { color: '#819084' },
  cdata: { color: '#819084' },
  punctuation: { color: '#b9c0b5' },
  property: { color: '#9fc6c0' },
  tag: { color: '#8eb6cf' },
  boolean: { color: '#c6a7d5' },
  number: { color: '#b8c98f' },
  constant: { color: '#b8c98f' },
  symbol: { color: '#b8c98f' },
  deleted: { color: '#e19a8d' },
  selector: { color: '#a8c89c' },
  'attr-name': { color: '#c9b88f' },
  string: { color: '#d6a58f' },
  char: { color: '#d6a58f' },
  builtin: { color: '#9fc6c0' },
  inserted: { color: '#a8c89c' },
  operator: { color: '#d0b887' },
  entity: { color: '#d0b887', cursor: 'help' },
  url: { color: '#9fc6c0' },
  atrule: { color: '#c6a7d5' },
  'attr-value': { color: '#d6a58f' },
  keyword: { color: '#c6a7d5' },
  function: { color: '#d8c38e' },
  'class-name': { color: '#9fc6c0' },
  regex: { color: '#d6a58f' },
  important: { color: '#e1b875', fontWeight: '600' },
  variable: { color: '#d4d8cf' },
};

export default function CodeEditor({ code, filename }) {
  const language = languageForFile(filename);
  if (!language) {
    return <div className='codeEditor codeEditor-plain'><pre><code>{code}</code></pre></div>;
  }
  return (
    <div className='codeEditor'>
      <SyntaxHighlighter
        language={language}
        style={theme}
        showLineNumbers
        lineNumberStyle={{ color: '#69736a', fontSize: '0.76rem', userSelect: 'none' }}
        codeTagProps={{ className: 'bonafile-code', style: { fontFamily: 'var(--font-code)', fontSize: '0.84rem', lineHeight: 1.6 } }}
        customStyle={{ margin: 0, padding: '1rem 1.2rem', background: 'transparent', fontFamily: 'var(--font-code)', fontSize: '0.84rem', lineHeight: 1.6 }}
      >
        {code}
      </SyntaxHighlighter>
    </div>
  );
}
