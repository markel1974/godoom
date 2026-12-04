package aabb

import "math/bits"

const (
	NullNode = ^uint32(0)
	// treeLocalStackCap fits typical BVH traversal depths cleanly on the caller stack without heap allocations.
	treeLocalStackCap = 64
)

// growLocalTreeStack expands a query traversal stack beyond its stack-allocated capacity.
func growLocalTreeStack(stack []uint32) []uint32 {
	next := make([]uint32, len(stack)*2)
	copy(next, stack)
	return next
}

// growLocalTreeStackMask expands both traversal stack and per-entry frustum mask beyond stack capacity.
func growLocalTreeStackMask(stack []uint32, mask []uint32) ([]uint32, []uint32) {
	newCap := len(stack) * 2
	nextStack := make([]uint32, newCap)
	copy(nextStack, stack)
	nextMask := make([]uint32, newCap)
	copy(nextMask, mask)
	return nextStack, nextMask
}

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

// Tree is a spatial data structure optimized for efficient querying and management of Axes-Aligned Bounding Boxes (AABBs).
type Tree struct {
	nodes              []*Node
	rootNodeIndex      uint32
	allocatedNodeCount uint32
	nextFreeNodeIndex  uint32
	nodeCapacity       uint32
	growthSize         uint32
	margin             float64
	version            uint64
}

// NewTree initializes and returns a new instance of Tree with a specified initial node capacity.
func NewTree(initialSize uint32, margin float64) *Tree {
	if initialSize == 0 {
		initialSize = 1
	}
	t := &Tree{
		rootNodeIndex:      NullNode,
		allocatedNodeCount: 0,
		nextFreeNodeIndex:  0,
		nodeCapacity:       initialSize,
		growthSize:         initialSize,
		nodes:              make([]*Node, initialSize),
		margin:             margin,
	}

	nodeSlab := make([]Node, initialSize)
	aabbSlab := make([]AABB, initialSize)
	for nodeIndex := uint32(0); nodeIndex < initialSize; nodeIndex++ {
		node := &nodeSlab[nodeIndex]
		aabbSlab[nodeIndex] = MakeAABB()
		node.aabb = &aabbSlab[nodeIndex]
		node.parentNodeIndex = NullNode
		node.leftNodeIndex = NullNode
		node.rightNodeIndex = NullNode
		node.nextNodeIndex = nodeIndex + 1
		t.nodes[nodeIndex] = node
	}
	nodeSlab[initialSize-1].nextNodeIndex = NullNode

	return t
}

// Version returns a monotonic counter incremented on spatial mutations (insert, remove, update, clear).
func (a *Tree) Version() uint64 {
	return a.version
}

// Capacity returns the maximum number of nodes the tree can hold.
func (a *Tree) Capacity() uint32 {
	return a.nodeCapacity
}

// EnsureCapacity expands the internal node pool so at least minCap nodes fit without incremental reallocations.
func (a *Tree) EnsureCapacity(minCap uint32) {
	if minCap <= a.nodeCapacity {
		return
	}
	newCap := max(a.nodeCapacity*2, minCap)
	a.growTo(newCap)
}

// GetSizes returns the root AABB width, height, depth, min X, min Z, max Y, and whether a root exists.
func (a *Tree) GetSizes() (w, h, d, minX, minZ, maxY float64, ok bool) {
	if a.rootNodeIndex == NullNode {
		return 0, 0, 0, 0, 0, 0, false
	}
	p := a.nodes[a.rootNodeIndex].aabb
	return p.GetWidth(), p.GetHeight(), p.GetDepth(), p.GetMinX(), p.GetMinZ(), p.GetMaxY(), true
}

// Clear resets the Tree to its initial empty state without deallocating the underlying structures.
func (a *Tree) Clear() {
	a.rootNodeIndex = NullNode
	a.allocatedNodeCount = 0
	a.nextFreeNodeIndex = 0
	for nodeIndex := uint32(0); nodeIndex < a.nodeCapacity; nodeIndex++ {
		node := a.nodes[nodeIndex]
		if obj := node.object; obj != nil {
			if ab := obj.GetAABB(); ab != nil {
				ab.SetIndex(-1)
			}
			node.object = nil
		}
		node.parentNodeIndex = NullNode
		node.leftNodeIndex = NullNode
		node.rightNodeIndex = NullNode
		node.nextNodeIndex = nodeIndex + 1
	}
	if a.nodeCapacity > 0 {
		a.nodes[a.nodeCapacity-1].nextNodeIndex = NullNode
	}
	a.version++
}

// IsEmpty reports whether the tree currently holds zero allocated nodes.
func (a *Tree) IsEmpty() bool {
	return a.allocatedNodeCount == 0
}

// ContainsObject reports in O(1) whether object currently maps to an active node in this tree.
func (a *Tree) ContainsObject(object IObject) bool {
	if object == nil {
		return false
	}
	ab := object.GetAABB()
	if ab == nil {
		return false
	}
	nodeIdx := ab.GetIndex()
	if nodeIdx < 0 || nodeIdx >= int64(len(a.nodes)) {
		return false
	}
	return a.nodes[uint32(nodeIdx)].object == object
}

// InsertObject inserts a new object into the Tree, updates its AABB, and associates it with a node index.
func (a *Tree) InsertObject(object IObject) {
	if object == nil {
		return
	}
	ab := object.GetAABB()
	if ab == nil {
		return
	}
	if idx := ab.GetIndex(); idx >= 0 && idx < int64(len(a.nodes)) && a.nodes[uint32(idx)].object == object {
		a.UpdateObject(object)
		return
	}
	nodeIndex, node := a.allocateNode()
	node.object = object
	node.aabb.ExpandInPlace(ab, a.margin)
	a.insertLeaf(nodeIndex)
	ab.SetIndex(int64(nodeIndex))
	a.version++
}

// RemoveObject removes the specified object from the Tree if it exists.
func (a *Tree) RemoveObject(object IObject) {
	if object == nil {
		return
	}
	ab := object.GetAABB()
	if ab == nil {
		return
	}
	nodeIdx := ab.GetIndex()
	if nodeIdx < 0 || nodeIdx >= int64(len(a.nodes)) {
		return
	}
	nodeIndex := uint32(nodeIdx)
	if a.nodes[nodeIndex].object != object {
		return
	}
	ab.SetIndex(-1)
	a.removeLeaf(nodeIndex)
	a.deallocateNode(nodeIndex)
	a.version++
}

// UpdateObject updates the position of an object in the tree by modifying its AABB and repositioning it if necessary.
func (a *Tree) UpdateObject(object IObject) {
	if object == nil {
		return
	}
	ab := object.GetAABB()
	if ab == nil {
		return
	}
	nodeIdx := ab.GetIndex()
	if nodeIdx < 0 || nodeIdx >= int64(len(a.nodes)) {
		return
	}
	nodeIndex := uint32(nodeIdx)
	node := a.nodes[nodeIndex]
	if node.object != object {
		return
	}
	if node.aabb.Contains(ab) {
		maxExcess := a.margin * 4.0
		if (node.aabb.maxX-node.aabb.minX)-(ab.maxX-ab.minX) <= maxExcess &&
			(node.aabb.maxY-node.aabb.minY)-(ab.maxY-ab.minY) <= maxExcess &&
			(node.aabb.maxZ-node.aabb.minZ)-(ab.maxZ-ab.minZ) <= maxExcess {
			return
		}
	}
	a.updateLeaf(nodeIndex, ab)
	a.version++
}

// QueryOverlaps identifies and returns all objects in the tree whose AABBs overlap with the given object's AABB.
// It is read-only and safe for concurrent calls on the same Tree.
func (a *Tree) QueryOverlaps(object IObject, callback func(object IObject) bool) {
	if a.rootNodeIndex == NullNode || object == nil {
		return
	}
	testAabb := object.GetAABB()
	if testAabb == nil {
		return
	}
	var localStack [treeLocalStackCap]uint32
	stack := localStack[:]
	stack[0] = a.rootNodeIndex
	stackIndex := 1

	for stackIndex > 0 {
		stackIndex--
		node := a.nodes[stack[stackIndex]]
		if node.aabb.Overlaps(testAabb) {
			if node.IsLeaf() {
				if node.object != object {
					if callback(node.object) {
						break
					}
				}
			} else {
				if stackIndex+2 > len(stack) {
					stack = growLocalTreeStack(stack)
				}
				stack[stackIndex+1] = node.rightNodeIndex
				stack[stackIndex] = node.leftNodeIndex
				stackIndex += 2
			}
		}
	}
}

// QueryPoint2d searches the tree for objects whose AABBs contain the given 2D point.
// It is read-only and safe for concurrent calls on the same Tree.
func (a *Tree) QueryPoint2d(px, py float64, callback func(object IObject) bool) {
	if a.rootNodeIndex == NullNode {
		return
	}
	var localStack [treeLocalStackCap]uint32
	stack := localStack[:]
	stack[0] = a.rootNodeIndex
	stackIndex := 1

	for stackIndex > 0 {
		stackIndex--
		node := a.nodes[stack[stackIndex]]
		if node.aabb.ContainsPoint2d(px, py) {
			if node.IsLeaf() {
				if callback(node.object) {
					break
				}
			} else {
				if stackIndex+2 > len(stack) {
					stack = growLocalTreeStack(stack)
				}
				stack[stackIndex+1] = node.rightNodeIndex
				stack[stackIndex] = node.leftNodeIndex
				stackIndex += 2
			}
		}
	}
}

// QueryPoint3d searches the tree for objects whose AABBs contain the given 3D point.
// It is read-only and safe for concurrent calls on the same Tree.
func (a *Tree) QueryPoint3d(px, py, pz float64, callback func(object IObject) bool) {
	if a.rootNodeIndex == NullNode {
		return
	}
	var localStack [treeLocalStackCap]uint32
	stack := localStack[:]
	stack[0] = a.rootNodeIndex
	stackIndex := 1

	for stackIndex > 0 {
		stackIndex--
		node := a.nodes[stack[stackIndex]]
		if node.aabb.ContainsPoint3d(px, py, pz) {
			if node.IsLeaf() {
				if callback(node.object) {
					break
				}
			} else {
				if stackIndex+2 > len(stack) {
					stack = growLocalTreeStack(stack)
				}
				stack[stackIndex+1] = node.rightNodeIndex
				stack[stackIndex] = node.leftNodeIndex
				stackIndex += 2
			}
		}
	}
}

// QueryFrustum traverses the tree and invokes the callback for each object whose AABB intersects with the specified frustum.
// It is read-only and safe for concurrent calls on the same Tree.
func (a *Tree) QueryFrustum(frustum *Frustum, callback func(object IObject) bool) {
	if a.rootNodeIndex == NullNode || frustum == nil {
		return
	}
	var localStack [treeLocalStackCap]uint32
	stack := localStack[:]
	stack[0] = a.rootNodeIndex
	stackIndex := 1

	for stackIndex > 0 {
		stackIndex--
		node := a.nodes[stack[stackIndex]]
		box := node.aabb
		if intersectFrustumBounds(box.minX, box.minY, box.minZ, box.maxX, box.maxY, box.maxZ, frustum) {
			if node.IsLeaf() {
				if callback(node.object) {
					break
				}
			} else {
				if stackIndex+2 > len(stack) {
					stack = growLocalTreeStack(stack)
				}
				stack[stackIndex+1] = node.rightNodeIndex
				stack[stackIndex] = node.leftNodeIndex
				stackIndex += 2
			}
		}
	}
}

// QueryFrustumsMask traverses the tree once against all frustums enabled in activeMask,
// pruning subtrees per frustum bit and invoking callback once per leaf with its matching bitmask.
// It is read-only and safe for concurrent calls on the same Tree.
func (a *Tree) QueryFrustumsMask(frustums *Frustums, activeMask uint32, callback func(object IObject, leafMask uint32) bool) {
	if a.rootNodeIndex == NullNode || frustums == nil || activeMask == 0 {
		return
	}
	container := frustums.Container
	fLen := len(container)
	if fLen == 0 {
		return
	}
	if fLen < 32 {
		activeMask &= (uint32(1) << fLen) - 1
		if activeMask == 0 {
			return
		}
	}
	var localStack [treeLocalStackCap]uint32
	stack := localStack[:]

	if activeMask&(activeMask-1) == 0 {
		f := container[bits.TrailingZeros32(activeMask)]
		if f == nil {
			return
		}
		stack[0] = a.rootNodeIndex
		stackIndex := 1
		for stackIndex > 0 {
			stackIndex--
			node := a.nodes[stack[stackIndex]]
			box := node.aabb
			if intersectFrustumBounds(box.minX, box.minY, box.minZ, box.maxX, box.maxY, box.maxZ, f) {
				if node.IsLeaf() {
					if callback(node.object, activeMask) {
						break
					}
				} else {
					if stackIndex+2 > len(stack) {
						stack = growLocalTreeStack(stack)
					}
					stack[stackIndex+1] = node.rightNodeIndex
					stack[stackIndex] = node.leftNodeIndex
					stackIndex += 2
				}
			}
		}
		return
	}

	var localMask [treeLocalStackCap]uint32
	stackMask := localMask[:]

	stack[0] = a.rootNodeIndex
	stackMask[0] = activeMask
	stackIndex := 1

	for stackIndex > 0 {
		stackIndex--
		node := a.nodes[stack[stackIndex]]
		mask := stackMask[stackIndex]
		box := node.aabb
		minX, minY, minZ := box.minX, box.minY, box.minZ
		maxX, maxY, maxZ := box.maxX, box.maxY, box.maxZ

		var hitMask uint32
		rem := mask
		for rem != 0 {
			bit := bits.TrailingZeros32(rem)
			rem &^= 1 << bit
			if f := container[bit]; f != nil && intersectFrustumBounds(minX, minY, minZ, maxX, maxY, maxZ, f) {
				hitMask |= 1 << bit
			}
		}
		if hitMask == 0 {
			continue
		}
		if node.IsLeaf() {
			if callback(node.object, hitMask) {
				break
			}
		} else {
			if stackIndex+2 > len(stack) {
				stack, stackMask = growLocalTreeStackMask(stack, stackMask)
			}
			stack[stackIndex+1] = node.rightNodeIndex
			stack[stackIndex] = node.leftNodeIndex
			stackMask[stackIndex+1] = hitMask
			stackMask[stackIndex] = hitMask
			stackIndex += 2
		}
	}
}

// QueryRay performs a raycast query against the AABB tree, calling the callback for each intersected object within range.
// It is read-only and safe for concurrent calls on the same Tree.
func (a *Tree) QueryRay(oX, oY, oZ, dirX, dirY, dirZ float64, maxDistance float64, callback func(object IObject, distance float64) (float64, bool)) {
	if a.rootNodeIndex == NullNode {
		return
	}
	invDirX := 1.0 / dirX
	invDirY := 1.0 / dirY
	invDirZ := 1.0 / dirZ

	root := a.nodes[a.rootNodeIndex]
	tRoot, hitRoot := root.aabb.IntersectRay(oX, oY, oZ, invDirX, invDirY, invDirZ)
	if !hitRoot || tRoot > maxDistance {
		return
	}
	if root.IsLeaf() {
		if tightAABB := root.object.GetAABB(); tightAABB != nil {
			tMinTight, hitTight := tightAABB.IntersectRay(oX, oY, oZ, invDirX, invDirY, invDirZ)
			if hitTight && tMinTight <= maxDistance {
				callback(root.object, tMinTight)
			}
		}
		return
	}

	var localStack [treeLocalStackCap]uint32
	stack := localStack[:]
	stack[0] = a.rootNodeIndex
	stackIndex := 1

	for stackIndex > 0 {
		stackIndex--
		node := a.nodes[stack[stackIndex]]
		if node.IsLeaf() {
			if tightAABB := node.object.GetAABB(); tightAABB != nil {
				tMinTight, hitTight := tightAABB.IntersectRay(oX, oY, oZ, invDirX, invDirY, invDirZ)
				if hitTight && tMinTight <= maxDistance {
					if newMax, ok := callback(node.object, tMinTight); ok && newMax < maxDistance {
						maxDistance = newMax
					}
				}
			}
			continue
		}

		leftIdx := node.leftNodeIndex
		rightIdx := node.rightNodeIndex
		tLeft, hitLeft := a.nodes[leftIdx].aabb.IntersectRay(oX, oY, oZ, invDirX, invDirY, invDirZ)
		tRight, hitRight := a.nodes[rightIdx].aabb.IntersectRay(oX, oY, oZ, invDirX, invDirY, invDirZ)

		hitLeft = hitLeft && tLeft <= maxDistance
		hitRight = hitRight && tRight <= maxDistance

		if hitLeft && hitRight {
			if stackIndex+2 > len(stack) {
				stack = growLocalTreeStack(stack)
			}
			if tLeft < tRight {
				stack[stackIndex+1] = leftIdx
				stack[stackIndex] = rightIdx
			} else {
				stack[stackIndex+1] = rightIdx
				stack[stackIndex] = leftIdx
			}
			stackIndex += 2
		} else if hitLeft {
			if stackIndex+1 > len(stack) {
				stack = growLocalTreeStack(stack)
			}
			stack[stackIndex] = leftIdx
			stackIndex++
		} else if hitRight {
			if stackIndex+1 > len(stack) {
				stack = growLocalTreeStack(stack)
			}
			stack[stackIndex] = rightIdx
			stackIndex++
		}
	}
}

// allocateNode manages the allocation of a new node in the tree, resizing the node array if capacity is exceeded.
func (a *Tree) allocateNode() (uint32, *Node) {
	if a.nextFreeNodeIndex == NullNode {
		grow := max(max(a.nodeCapacity, a.growthSize), 16)
		a.growTo(a.nodeCapacity + grow)
	}

	nodeIndex := a.nextFreeNodeIndex
	allocatedNode := a.nodes[nodeIndex]
	allocatedNode.parentNodeIndex = NullNode
	allocatedNode.leftNodeIndex = NullNode
	allocatedNode.rightNodeIndex = NullNode
	a.nextFreeNodeIndex = allocatedNode.nextNodeIndex
	a.allocatedNodeCount++

	return nodeIndex, allocatedNode
}

// deallocateNode removes a node from the tree, marking it as free and linking it to the free list for reuse.
func (a *Tree) deallocateNode(nodeIndex uint32) {
	if nodeIndex < uint32(len(a.nodes)) {
		deallocatedNode := a.nodes[nodeIndex]
		deallocatedNode.object = nil
		deallocatedNode.nextNodeIndex = a.nextFreeNodeIndex
		a.nextFreeNodeIndex = nodeIndex
		a.allocatedNodeCount--
	}
}

// insertLeaf inserts a new leaf node with the given index into the AABB tree, adjusting the tree structure as needed.
func (a *Tree) insertLeaf(leafNodeIndex uint32) {
	if a.rootNodeIndex == NullNode {
		a.rootNodeIndex = leafNodeIndex
		return
	}

	treeNodeIndex := a.rootNodeIndex
	treeNode := a.nodes[treeNodeIndex]
	leafNode := a.nodes[leafNodeIndex]

	for !treeNode.IsLeaf() {
		leftNodeIndex := treeNode.leftNodeIndex
		rightNodeIndex := treeNode.rightNodeIndex
		leftNode := a.nodes[leftNodeIndex]
		rightNode := a.nodes[rightNodeIndex]

		combinedAabbSurfaceArea := treeNode.aabb.GetSurfaceAreaMerged(leafNode.aabb)

		newParentNodeCost := 2.0 * combinedAabbSurfaceArea
		minimumPushDownCost := 2.0 * (combinedAabbSurfaceArea - treeNode.aabb.GetSurfaceArea())

		var costLeft float64
		var costRight float64
		leftMergeSurfaceArea := leafNode.aabb.GetSurfaceAreaMerged(leftNode.aabb)
		rightMergeSurfaceArea := leafNode.aabb.GetSurfaceAreaMerged(rightNode.aabb)
		if leftNode.IsLeaf() {
			costLeft = leftMergeSurfaceArea + minimumPushDownCost
		} else {
			costLeft = (leftMergeSurfaceArea - leftNode.aabb.GetSurfaceArea()) + minimumPushDownCost
		}
		if rightNode.IsLeaf() {
			costRight = rightMergeSurfaceArea + minimumPushDownCost
		} else {
			costRight = (rightMergeSurfaceArea - rightNode.aabb.GetSurfaceArea()) + minimumPushDownCost
		}

		if newParentNodeCost < costLeft && newParentNodeCost < costRight {
			break
		}

		if costLeft < costRight {
			treeNodeIndex = leftNodeIndex
			treeNode = leftNode
		} else {
			treeNodeIndex = rightNodeIndex
			treeNode = rightNode
		}
	}

	leafSiblingIndex := treeNodeIndex
	leafSibling := treeNode
	oldParentIndex := leafSibling.parentNodeIndex

	newParentIndex, newParent := a.allocateNode()
	newParent.parentNodeIndex = oldParentIndex
	newParent.aabb.MergeInPlace(leafNode.aabb, leafSibling.aabb)
	newParent.leftNodeIndex = leafSiblingIndex
	newParent.rightNodeIndex = leafNodeIndex

	leafNode.parentNodeIndex = newParentIndex
	leafSibling.parentNodeIndex = newParentIndex

	if oldParentIndex == NullNode {
		a.rootNodeIndex = newParentIndex
	} else {
		oldParent := a.nodes[oldParentIndex]
		if oldParent.leftNodeIndex == leafSiblingIndex {
			oldParent.leftNodeIndex = newParentIndex
		} else {
			oldParent.rightNodeIndex = newParentIndex
		}
		a.expandUpwards(oldParentIndex, leafNode.aabb)
	}
}

// removeLeaf removes a leaf node from the Tree by reassigning its sibling and restructuring the tree as necessary.
func (a *Tree) removeLeaf(leafNodeIndex uint32) {
	if leafNodeIndex == a.rootNodeIndex {
		a.rootNodeIndex = NullNode
		return
	}
	leafNode := a.nodes[leafNodeIndex]
	parentNodeIndex := leafNode.parentNodeIndex
	parentNode := a.nodes[parentNodeIndex]
	grandParentNodeIndex := parentNode.parentNodeIndex
	var siblingNodeIndex uint32
	if parentNode.leftNodeIndex == leafNodeIndex {
		siblingNodeIndex = parentNode.rightNodeIndex
	} else {
		siblingNodeIndex = parentNode.leftNodeIndex
	}
	siblingNode := a.nodes[siblingNodeIndex]
	if grandParentNodeIndex != NullNode {
		grandParentNode := a.nodes[grandParentNodeIndex]
		if grandParentNode.leftNodeIndex == parentNodeIndex {
			grandParentNode.leftNodeIndex = siblingNodeIndex
		} else {
			grandParentNode.rightNodeIndex = siblingNodeIndex
		}
		siblingNode.parentNodeIndex = grandParentNodeIndex
		a.deallocateNode(parentNodeIndex)
		a.fixUpwardsTree(grandParentNodeIndex)
	} else {
		a.rootNodeIndex = siblingNodeIndex
		siblingNode.parentNodeIndex = NullNode
		a.deallocateNode(parentNodeIndex)
	}
	leafNode.parentNodeIndex = NullNode
}

// updateLeaf removes the leaf, updates its expanded AABB, and reinserts it into the tree.
func (a *Tree) updateLeaf(leafNodeIndex uint32, newAABB *AABB) {
	node := a.nodes[leafNodeIndex]
	a.removeLeaf(leafNodeIndex)
	node.aabb.ExpandInPlace(newAABB, a.margin)
	a.insertLeaf(leafNodeIndex)
}

func (a *Tree) expandUpwards(treeNodeIndex uint32, leafAABB *AABB) {
	for treeNodeIndex != NullNode {
		treeNode := a.nodes[treeNodeIndex]
		if treeNode.aabb.Contains(leafAABB) {
			break
		}
		treeNode.aabb.MergeInPlace(treeNode.aabb, leafAABB)
		a.rotateSAH(treeNodeIndex)
		treeNodeIndex = treeNode.parentNodeIndex
	}
}

func (a *Tree) fixUpwardsTree(treeNodeIndex uint32) {
	for treeNodeIndex != NullNode {
		treeNode := a.nodes[treeNodeIndex]
		leftNode := a.nodes[treeNode.leftNodeIndex]
		rightNode := a.nodes[treeNode.rightNodeIndex]
		treeNode.aabb.MergeInPlace(leftNode.aabb, rightNode.aabb)
		a.rotateSAH(treeNodeIndex)
		treeNodeIndex = treeNode.parentNodeIndex
	}
}

// rotateSAH evaluates the four child-grandchild swaps under nodeIndex and applies the one
// that strictly minimizes the child's surface area.
func (a *Tree) rotateSAH(nodeIndex uint32) {
	nodeA := a.nodes[nodeIndex]
	iB := nodeA.leftNodeIndex
	iC := nodeA.rightNodeIndex
	nodeB := a.nodes[iB]
	nodeC := a.nodes[iC]

	bestGain := 0.0
	bestCase := 0

	if !nodeC.IsLeaf() {
		saC := nodeC.aabb.GetSurfaceArea()
		nodeF := a.nodes[nodeC.leftNodeIndex]
		nodeG := a.nodes[nodeC.rightNodeIndex]

		if gain := saC - nodeB.aabb.GetSurfaceAreaMerged(nodeG.aabb); gain > bestGain {
			bestGain = gain
			bestCase = 1 // swap B <-> F
		}
		if gain := saC - nodeF.aabb.GetSurfaceAreaMerged(nodeB.aabb); gain > bestGain {
			bestGain = gain
			bestCase = 2 // swap B <-> G
		}
	}

	if !nodeB.IsLeaf() {
		saB := nodeB.aabb.GetSurfaceArea()
		nodeD := a.nodes[nodeB.leftNodeIndex]
		nodeE := a.nodes[nodeB.rightNodeIndex]

		if gain := saB - nodeC.aabb.GetSurfaceAreaMerged(nodeE.aabb); gain > bestGain {
			bestGain = gain
			bestCase = 3 // swap C <-> D
		}
		if gain := saB - nodeD.aabb.GetSurfaceAreaMerged(nodeC.aabb); gain > bestGain {
			bestGain = gain
			bestCase = 4 // swap C <-> E
		}
	}

	switch bestCase {
	case 1:
		iF := nodeC.leftNodeIndex
		nodeF := a.nodes[iF]
		nodeG := a.nodes[nodeC.rightNodeIndex]
		nodeA.leftNodeIndex = iF
		nodeF.parentNodeIndex = nodeIndex
		nodeC.leftNodeIndex = iB
		nodeB.parentNodeIndex = iC
		nodeC.aabb.MergeInPlace(nodeB.aabb, nodeG.aabb)
	case 2:
		iG := nodeC.rightNodeIndex
		nodeF := a.nodes[nodeC.leftNodeIndex]
		nodeG := a.nodes[iG]
		nodeA.leftNodeIndex = iG
		nodeG.parentNodeIndex = nodeIndex
		nodeC.rightNodeIndex = iB
		nodeB.parentNodeIndex = iC
		nodeC.aabb.MergeInPlace(nodeF.aabb, nodeB.aabb)
	case 3:
		iD := nodeB.leftNodeIndex
		nodeD := a.nodes[iD]
		nodeE := a.nodes[nodeB.rightNodeIndex]
		nodeA.rightNodeIndex = iD
		nodeD.parentNodeIndex = nodeIndex
		nodeB.leftNodeIndex = iC
		nodeC.parentNodeIndex = iB
		nodeB.aabb.MergeInPlace(nodeC.aabb, nodeE.aabb)
	case 4:
		iE := nodeB.rightNodeIndex
		nodeD := a.nodes[nodeB.leftNodeIndex]
		nodeE := a.nodes[iE]
		nodeA.rightNodeIndex = iE
		nodeE.parentNodeIndex = nodeIndex
		nodeB.rightNodeIndex = iC
		nodeC.parentNodeIndex = iB
		nodeB.aabb.MergeInPlace(nodeD.aabb, nodeC.aabb)
	}
}

// growTo increases the tree's node capacity and links the added nodes into the free list.
func (a *Tree) growTo(newCap uint32) {
	if newCap <= a.nodeCapacity {
		return
	}
	prevCap := a.nodeCapacity
	added := newCap - prevCap
	nodes := make([]*Node, newCap)
	copy(nodes, a.nodes)

	nodeSlab := make([]Node, added)
	aabbSlab := make([]AABB, added)
	for i := range added {
		nodeIdx := prevCap + i
		node := &nodeSlab[i]
		aabbSlab[i] = MakeAABB()
		node.aabb = &aabbSlab[i]
		node.parentNodeIndex = NullNode
		node.leftNodeIndex = NullNode
		node.rightNodeIndex = NullNode
		node.nextNodeIndex = nodeIdx + 1
		nodes[nodeIdx] = node
	}
	nodeSlab[added-1].nextNodeIndex = a.nextFreeNodeIndex
	a.nodes = nodes
	a.nodeCapacity = newCap
	a.nextFreeNodeIndex = prevCap
}
