package aabb

// Node represents an entry in an AABB tree, linking an object with its hierarchy state.
type Node struct {
	aabb            *AABB
	object          IObject
	parentNodeIndex uint32
	leftNodeIndex   uint32
	rightNodeIndex  uint32
	nextNodeIndex   uint32
}

// IsLeaf reports whether n is a leaf node.
func (n *Node) IsLeaf() bool {
	return n.leftNodeIndex == NullNode
}
