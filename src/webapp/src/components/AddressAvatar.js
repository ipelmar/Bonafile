import React from 'react';
import { getGradientColors } from 'web3-avatar';

/** Square, address-derived gradient avatar. All rendering is local. */
export default function AddressAvatar({ address, size = 36 }) {
  if (!address || !/^0x[\da-f]{40}$/i.test(address)) return null;

  const [base, colorA, colorB, colorC, colorD] = getGradientColors(address.toLowerCase());
  return (
    <span
      className='address-avatar'
      role='img'
      aria-label={`Address avatar for ${address}`}
      style={{
        display: 'inline-block',
        width: `${size}px`,
        height: `${size}px`,
        flex: '0 0 auto',
        borderRadius: '0',
        boxSizing: 'border-box',
        backgroundColor: base,
        backgroundImage: `radial-gradient(at 66% 77%, ${colorA} 0, transparent 52%), radial-gradient(at 29% 97%, ${colorB} 0, transparent 54%), radial-gradient(at 99% 30%, ${colorC} 0, transparent 57%), radial-gradient(at 20% 18%, ${colorD} 0, transparent 58%)`,
      }}
    />
  );
}
