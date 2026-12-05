#!/usr/bin/env node
'use strict';

const http = require('node:http');

const address = process.argv[2];
const amount = process.argv[3] || '10';
const rpcURL = new URL(process.env.BONAFILE_LOCAL_RPC || 'http://127.0.0.1:8545');

if (!address || !/^0x[0-9a-fA-F]{40}$/.test(address)) {
  console.error('Usage: node src/contracts/scripts/fund-local-account.js <address> [amount-in-ETH]');
  process.exit(2);
}
if (!/^(?:0|[1-9]\d*)(?:\.\d{1,18})?$/.test(amount) || /^0(?:\.0+)?$/.test(amount)) {
  console.error('Amount must be a positive decimal with at most 18 fractional digits.');
  process.exit(2);
}
if (rpcURL.protocol !== 'http:' || !['127.0.0.1', 'localhost', '::1', '[::1]'].includes(rpcURL.hostname)) {
  console.error('Funding is restricted to an HTTP local RPC endpoint.');
  process.exit(2);
}

const [whole, fraction = ''] = amount.split('.');
const weiToAdd = BigInt(whole) * 10n ** 18n + BigInt(fraction.padEnd(18, '0'));
let requestID = 0;

function rpc(method, params = []) {
  return new Promise((resolve, reject) => {
    const body = JSON.stringify({ jsonrpc: '2.0', id: ++requestID, method, params });
    const request = http.request(rpcURL, {
      method: 'POST',
      headers: { 'content-type': 'application/json', 'content-length': Buffer.byteLength(body) },
      timeout: 3000,
    }, response => {
      let data = '';
      response.setEncoding('utf8');
      response.on('data', chunk => { data += chunk; });
      response.on('end', () => {
        try {
          const result = JSON.parse(data);
          if (response.statusCode !== 200) return reject(new Error(`RPC returned HTTP ${response.statusCode}.`));
          if (result.error) return reject(new Error(result.error.message || `RPC method ${method} failed.`));
          resolve(result.result);
        } catch (error) {
          reject(error);
        }
      });
    });
    request.on('timeout', () => request.destroy(new Error('Local RPC request timed out.')));
    request.on('error', reject);
    request.end(body);
  });
}

function formatEther(wei) {
  const wholeEther = wei / 10n ** 18n;
  const fractionEther = (wei % 10n ** 18n).toString().padStart(18, '0').replace(/0+$/, '');
  return fractionEther ? `${wholeEther}.${fractionEther}` : wholeEther.toString();
}

async function main() {
  const chainID = await rpc('eth_chainId');
  if (BigInt(chainID) !== 31337n) {
    throw new Error(`Expected local chain 31337, received ${BigInt(chainID).toString()}. Start Bonafile with ./scripts/test-local.sh.`);
  }

  const currentBalance = BigInt(await rpc('eth_getBalance', [address, 'latest']));
  const newBalance = currentBalance + weiToAdd;
  await rpc('hardhat_setBalance', [address, `0x${newBalance.toString(16)}`]);
  await rpc('evm_mine');

  const confirmedBalance = BigInt(await rpc('eth_getBalance', [address, 'latest']));
  console.log(`Added ${amount} test ETH to ${address}`);
  console.log(`New balance: ${formatEther(confirmedBalance)} ETH on chain 31337`);
}

main().catch(error => {
  console.error(`Could not fund local account: ${error.message}`);
  process.exitCode = 1;
});
