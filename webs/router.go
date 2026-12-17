// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package webs

// 创建路由器，在NewWeb()中调用，不需要手动调用
func newRouter() (router *Router) {
	return &Router{
		router_ok: false,
		not_found: &NotFoundFloor{},
	}
}

// 创建路由，行为是增加根节点
func (router *Router) buildRouter(f FloorInterface, config Configer) (root *NodeTree) {
	root = AddRootNode(f, config)
	router.node_tree = root
	router.router_ok = true
	return root
}

// 找到现在需要去运行的Floor
func (r *Router) getRunFloor(rt Runtime) (runfloor FloorInterface, rtn Runtime) {
	if r.node_tree == nil {
		return r.not_found, rt
	}
	np, rtn, nothing := r.node_tree.getRunFloor(rt)
	if np == nil {
		return r.not_found, rtn
	}
	// 如果最终返回的是一个Door
	if np.node_type == NODE_IS_DOOR {
		if np.door == nil {
			return r.not_found, rtn
		}
		floorlist := np.door.FloorList()
		fname := "/"
		if len(rtn.NowRoutePath) > 0 {
			fname = rtn.NowRoutePath[0]
		}
		dfloor, fok := floorlist[fname]
		if fok == false || dfloor == nil {
			return r.not_found, rtn
		}
		if len(rtn.NowRoutePath) > 0 {
			rtn.NowRoutePath = rtn.NowRoutePath[1:]
		}
		return dfloor, rtn
	}
	if nothing == true || np.floor == nil {
		return r.not_found, rtn
	}
	return np.floor, rtn
}
