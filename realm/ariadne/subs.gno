package ariadne

// Follow / Unfollow land in milestone 5. The storage slot for followers
// lives here now so the data-model-level layout never changes under the
// crawler once the realm is deployed; adding a `followers` AVL tree
// later would renumber nothing, but keeping all storage declarations in
// one place makes the schema easier to audit.
//
// The spec (section 4.1):
//   followers: family base -> *avl.Tree (set of addresses)
//
// Intentionally left empty until milestone 5.
