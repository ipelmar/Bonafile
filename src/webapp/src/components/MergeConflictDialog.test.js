import React, { useState } from 'react';
import { render, screen, fireEvent } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import MergeConflictDialog from './MergeConflictDialog';

it('keeps an edited file while resolving another path and submits both choices', async () => {
  vi.stubGlobal('fetch', vi.fn(async url => new Response(url.includes('change=source') ? 'incoming' : 'original', { headers: { 'content-type': 'text/plain' } })));
  const submit = vi.fn();
  function Fixture() {
    const [resolution, setResolution] = useState({ paths: ['a.txt','b.txt'], editable: ['a.txt'], choices: {}, edits: {},
      target: 'Demo', source: 'Demo@feat', versions: { Source: ['source'], Target: ['target'], Base: ['base'] } });
    return <MergeConflictDialog resolution={resolution} setResolution={setResolution} projectName="Demo" onClose={() => {}}
      onSubmit={event => { event.preventDefault(); submit(resolution); }} />;
  }
  try {
    render(<Fixture />);
    const review = screen.getByRole('button', { name: 'Request review' });
    expect(review.disabled).toBe(true);
    fireEvent.click(await screen.findByRole('button', { name: 'Edit from source' }));
    expect(screen.getByLabelText('Merged result').value).toBe('incoming');
    fireEvent.change(screen.getByLabelText('Merged result'), {target:{value:'combined'}});
    fireEvent.change(screen.getByLabelText('Conflicting file'), {target:{value:'b.txt'}});
    fireEvent.click(screen.getByRole('button', {name:'Use target'}));
    fireEvent.click(review);
    expect(submit.mock.calls[0][0]).toMatchObject({choices:{'a.txt':'edit','b.txt':'target'},edits:{'a.txt':'combined'}});
  } finally { vi.unstubAllGlobals(); }
});
