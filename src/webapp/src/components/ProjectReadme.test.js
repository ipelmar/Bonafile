import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import ProjectReadme, { rootReadme } from './ProjectReadme';

it('selects a root Markdown README ahead of plain text and excludes directories', () => {
  expect(rootReadme(['README', 'docs\\README.md', 'readme.MD'], [])).toBe('readme.MD');
  expect(rootReadme(['README', 'docs\\README.md'], ['README'])).toBeUndefined();
});

it('renders Markdown and opens linked files in the repository', () => {
  const open = vi.fn();
  render(<ProjectReadme readme={{ name: 'README.md', changes: [], text: '# Welcome\n\n[Guide](docs/guide.md)' }}
    files={['docs\\guide.md']} projectName="demo" onOpenFile={open} />);
  expect(screen.getByRole('heading', { name: 'Welcome' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Guide' }));
  expect(open).toHaveBeenCalledWith('docs\\guide.md');
});
