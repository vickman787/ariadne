// Operator-editable configuration for the static web app. No build
// step, no .env; change these values and refresh.
//
// The defaults below point at the deployed Ariadne realm on Gno
// mainnet. To develop against a local gnodev instead:
//   RPC_ENDPOINT = 'http://127.0.0.1:26657'
//   REALM        = 'gno.land/r/ariadne'
//   CHAIN_ID     = 'dev'
export const RPC_ENDPOINT = 'https://rpc.gno.land:443';
export const RPC_FALLBACKS = [];
export const REALM = 'gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne';
// Chain id passed to Adena when signing Follow/Unfollow transactions.
export const CHAIN_ID = 'gnoland-1';
