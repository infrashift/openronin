// An example node pool specification. Apply it with "ronin node pool apply".
// The field names are the names of the API JSON, with the same case.
NodePool: {
	Name:        "example"
	Description: "Example node pool"

	// Meta is optional metadata on the node pool, as key-value pairs. The
	// scheduler does not use the metadata of a node pool.
	Meta: {
		environment: "prod"
		owner:       "sre"
	}
}
