// Operator-editable configuration for the static web app. No build
// step, no .env; change these two values and refresh.
//
// Defaults below target a local gnodev so the dev server is useful
// without a testnet deploy. Switch to Onyx by setting:
//   RPC_ENDPOINT = 'https://rpc.gno.land:443'
//   REALM        = 'gno.land/r/<your-deployer-address>/ariadne'
//   CHAIN_ID     = 'onyx-1'
export const RPC_ENDPOINT = 'http://127.0.0.1:26657';
export const REALM = 'gno.land/r/ariadne';
// Chain id passed to Adena when signing Follow/Unfollow transactions.
export const CHAIN_ID = 'dev';
