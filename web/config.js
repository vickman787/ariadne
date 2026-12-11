// Operator-editable configuration for the static web app. No build
// step, no .env; change these values and refresh.
//
// The defaults below point at the deployed Ariadne realm on Onyx.
// To develop against a local gnodev instead:
//   RPC_ENDPOINT = 'http://127.0.0.1:26657'
//   REALM        = 'gno.land/r/ariadne'
//   CHAIN_ID     = 'dev'
//
// Onyx RPC endpoints (same chain_id onyx-1). The app tries RPC_ENDPOINT
// first; if a request fails, it retries against each entry in
// RPC_FALLBACKS in order. Keep the healthier mirror first.
//   https://onyx.rpc.onbloc.xyz:443         — onbloc mirror (default)
//   https://rpc.onyx.testnets.gno.land:443  — official, can be overloaded
export const RPC_ENDPOINT = 'https://onyx.rpc.onbloc.xyz:443';
export const RPC_FALLBACKS = [
  'https://rpc.onyx.testnets.gno.land:443',
];
export const REALM = 'gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne';
// Chain id passed to Adena when signing Follow/Unfollow transactions.
export const CHAIN_ID = 'onyx-1';
