import React, { useEffect, useState } from 'react';
import { PixelButton } from './PixelUI';
import PixelIcon from './PixelIcon';
import '../css/change-tree.css';

const markers = { added: 'A', modified: 'M', deleted: 'D' };

// Status includes directory entries for added/deleted folders, but only
// file paths when a file changes inside an existing folder.
export function buildTree(changes = []) {
  const root = { children: new Map() };
  for (const change of changes) {
    let parent = root;
    let path = '';
    for (const name of change.path.split('/')) {
      path = path ? `${path}/${name}` : name;
      if (!parent.children.has(name)) {
        parent.children.set(name, { name, path, children: new Map() });
      }
      parent = parent.children.get(name);
    }
    parent.kind = change.kind;
    parent.directory = change.directory;
  }

  function finish(node) {
    // A file replaced by a directory (or vice versa) changes type as a unit.
    const replacement = node.directory && node.kind === 'modified';
    node.children = replacement ? [] : Array.from(node.children.values(), finish);
    node.folder = node.directory || node.children.length > 0;
    node.children.sort((a, b) => Number(b.folder) - Number(a.folder) || a.name.localeCompare(b.name));
    node.leaves = node.children.length ? node.children.flatMap(child => child.leaves) : node.path ? [node.path] : [];
    return node;
  }
  return finish(root);
}

// Sending a partially selected parent would include its unselected siblings.
function selectedPaths(nodes, selected) {
  return nodes.flatMap(node => {
    if (node.kind && node.leaves.every(path => selected.has(path))) return [node.path];
    return selectedPaths(node.children, selected);
  });
}

function Selection({ node, label, selected, toggle, busy }) {
  const count = node.leaves.filter(path => selected.has(path)).length;
  const mixed = count > 0 && count < node.leaves.length;
  return (
    <input type='checkbox' aria-label={label} disabled={busy}
      checked={count === node.leaves.length}
      ref={input => { if (input) input.indeterminate = mixed; }}
      onChange={() => toggle(node)} />
  );
}

function Rows({ nodes, expanded, onExpand, selection }) {
  return (
    <ul>
      {nodes.map(node => {
        const open = expanded.has(node.path);
        const expandable = node.children.length > 0;
        const replacement = node.directory && node.kind === 'modified';
        const label = replacement ? 'Type change' : node.kind;
        return (
          <li key={node.path}>
            <div className='change-row'>
              <Selection node={node} label={`Select ${node.path}`} {...selection} />
              <button type='button' className='change-entry' title={node.path}
                aria-expanded={expandable ? open : undefined}
                disabled={!expandable && selection.busy}
                onClick={() => expandable ? onExpand(node.path) : selection.toggle(node)}>
                <span className='change-chevron'>{expandable && <PixelIcon name='next' size={10} />}</span>
                <PixelIcon name={node.folder ? 'folder' : 'file'} size={16} />
                <span className='change-name'>{node.name}</span>
                {expandable && <small>{node.leaves.length}</small>}
                {label && <span className='change-kind' title={label} aria-label={label}>
                  {replacement ? 'T' : markers[node.kind]}
                </span>}
              </button>
            </div>
            {expandable && open && (
              <Rows nodes={node.children} expanded={expanded} onExpand={onExpand} selection={selection} />
            )}
          </li>
        );
      })}
    </ul>
  );
}

export default function ChangeTree({ title, tree, action, busy, onApply, onDiff, onDiscard, staged }) {
  const [selected, setSelected] = useState(new Set());
  const [expanded, setExpanded] = useState(new Set());
  const paths = selectedPaths(tree.children, selected);
  const count = tree.leaves.filter(path => selected.has(path)).length;

  useEffect(() => {
    setSelected(previous => {
      const remaining = tree.leaves.filter(path => previous.has(path));
      return remaining.length === previous.size ? previous : new Set(remaining);
    });
  }, [tree]);

  function toggle(node) {
    setSelected(previous => {
      const next = new Set(previous);
      const remove = node.leaves.every(path => previous.has(path));
      for (const path of node.leaves) {
        if (remove) next.delete(path);
        else next.add(path);
      }
      return next;
    });
  }

  function onExpand(path) {
    setExpanded(previous => {
      const next = new Set(previous);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  }

  async function apply(all) {
    if (await onApply(all ? [] : paths, all)) setSelected(new Set());
  }

  return (
    <section className={`change-tree ${staged ? 'is-staged' : 'is-unstaged'}`} aria-label={title}>
      <header>
        <h3><PixelIcon name={staged ? 'commit' : 'folder'} size={17} />{title}</h3>
        <small>{count ? `${count} / ${tree.leaves.length}` : tree.leaves.length}</small>
      </header>
      {tree.leaves.length ? (
        <>
          <div className='change-scroll'>
            <Rows nodes={tree.children} expanded={expanded} onExpand={onExpand}
              selection={{ selected, toggle, busy }} />
          </div>
          <div className='change-toolbar'>
            <Selection node={tree} label={`Select all ${title.toLowerCase()} changes`}
              selected={selected} toggle={toggle} busy={busy} />
            <PixelButton disabled={busy} onClick={() => onDiff(paths)}>
              {count ? 'Diff selected' : 'Diff all'}
            </PixelButton>
            {onDiscard && <PixelButton disabled={busy || !count} onClick={() => onDiscard(paths)}>Discard selected</PixelButton>}
            <PixelButton disabled={busy} onClick={() => apply(count === 0)}>
              {count ? `${action} (${count})` : `${action} all`}
            </PixelButton>
          </div>
        </>
      ) : <div className='change-empty'>No {title.toLowerCase()} changes</div>}
    </section>
  );
}
