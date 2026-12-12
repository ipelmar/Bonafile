import React from 'react';

const shapes = {
  project: 'M2 2h5v2h2v2h5v2h2v7H0V4h2V2zm2 2v2H2v7h12V8h-2V6H7V4H4z',
  branch: 'M3 1h3v3H5v2h5V4h3v3h-3V6H6v4h4v2H6v2h1v3H4v-3h1v-4H4V7h1V4H3V1zm7 8h3v3h-1v2h1v3h-3v-3h1v-2h-1V9z',
  fork: 'M2 1h3v3H4v2h4V4h3v3H8v2h4v2H8v2h1v3H6v-3h1v-2H4V4H2V1zm9 8h3v3h-1v2h1v3h-3v-3h1v-2h-1V9z',
  merge: 'M2 1h3v3H4v2h4V4h3v3H8v2H5v2h2v3h1v3H5v-3h1v-1H4V4H2V1zm8 8h3v3h-1v2h1v3h-3v-3h1v-2h-1V9z',
  team: 'M2 2h4v4H2V2zm8 0h4v4h-4V2zM1 8h6v2H5v2H2v2H0v-3h2V9H1V8zm7 0h7v2h-2v2h-1v3h-2v-3H8v-2H7v-2h1zm1 6h5v2H9v-2z',
  commit: 'M1 2h14v3H1V2zm2 2v1h2V4H3zm-2 4h14v3H1V8zm2 2v1h2v-1H3zm-2 4h14v3H1v-3zm2 2v1h2v-1H3z',
  sparkle: 'M7 0h2v5h5v2H9v5H7V7H2V5h5V0zm6 9h2v2h2v2h-2v2h-2v-2h-2v-2h2V9z',
  folder: 'M1 2h5l2 2h7v10H1V2zm2 2v8h10V6H7L5 4H3z',
  previous: 'M10 1h4v3h-2v2h-2v2H8v2h2v2h2v2h2v3h-4v-2H8v-2H6v-2H4V8h2V6h2V4h2V1z',
  next: 'M10 1h4v3h-2v2h-2v2H8v2h2v2h2v2h2v3h-4v-2H8v-2H6v-2H4V8h2V6h2V4h2V1z',
  clock: 'M5 0h6v2h3v3h2v6h-2v3h-3v2H5v-2H2v-3H0V5h2V2h3V0z M5 3H4v2H2v6h2v2h8v-2h2V5h-2V3H5z',
  person: 'M5 1h6v2h2v5h-2v2H5V8H3V3h2V1zm1 2v4h4V3H6zm-3 8h10v2h2v3H1v-3h2v-2z',
  edit: 'M11 1h3v2h1v3h-2v2h-2v2H9v2H7v2H1v-6h2V6h2V4h2V2h2V1h2zm-1 3H9v2H7v2H5v2H3v2h2v-1h2V9h2V7h2V5h1V4h-2z',
};

export default function PixelIcon({ name = 'project', className = '', size = 22, title }) {
  const isArrow = name === 'previous' || name === 'next';
  const arrowTransform = name === 'next'
    ? 'translate(16 0) scale(-1 1) translate(-1 -1)'
    : 'translate(-1 -1)';
  return (
    <svg
      className={`pixel-icon ${className}`}
      width={size}
      height={size}
      viewBox='0 0 16 16'
      fill='currentColor'
      shapeRendering='crispEdges'
      aria-hidden={title ? undefined : 'true'}
      role={title ? 'img' : undefined}
      focusable='false'
    >
      {title && <title>{title}</title>}
      {name === 'clock' ? (
        <>
          <path d={shapes.clock} fillRule='evenodd' />
          <path d='M7 4h2v4l3 2-1 2-4-3V4z' />
        </>
      ) : <path d={shapes[name] || shapes.project} transform={isArrow ? arrowTransform : undefined} />}
    </svg>
  );
}
