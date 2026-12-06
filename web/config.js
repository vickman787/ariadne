// Operator-editable configuration for the static web app. No build
// step, no .env; change these two values and refresh.
//
// Defaults below target a local gnodev so the dev server is useful
// without a testnet deploy. Switch to Onyx by setting:
//   RPC_ENDPOINT = 'https://rpc.gno.land:443'
//   REALM        = 'gno.land/r/<your-deployer-address>/ariadne'
//   CHAIN_ID     = 'onyx-1'
export const RPC_ENDPOINT = 'https://rpc.gno.land:443';
export const REALM = 'gno.land/r/g177z3rnj4p6kch7vlc4ea6z2ny2qj8yu5e04uzg/ariadne';
// Chain id passed to Adena when signing Follow/Unfollow transactions.
export const CHAIN_ID = 'onyx-1';
