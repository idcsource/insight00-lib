// Insight 0+0 [ 洞悉 0+0 ]
// InDimensions Construct Source [ 忆黛蒙逝·建造源 ] -> idcsource@gmail.com
// Stephen Fire Meditation Qin [ 火志溟 ] -> firemeditation@gmail.com
// This source code is governed by GNU LGPL v3 license

package webs

import "fmt"

// 创建根节点，内部调用使用，不需要直接新建
func AddRootNode(f FloorInterface, config Configer) (root *NodeTree) {
	return &NodeTree{
		name:        "Index",
		mark:        "",
		config:      config,
		if_children: false,
		node_type:   NODE_IS_ROOT,
		children:    make(map[string]*NodeTree),
		floor:       f,
	}
}

// childrenMap 保证children可用（零值NodeTree也能安全添加子节点）
func (nt *NodeTree) childrenMap() map[string]*NodeTree {
	if nt.children == nil {
		nt.children = make(map[string]*NodeTree)
	}
	return nt.children
}

// checkMark 检查mark是否合法，返回错误用于提示调用方
func checkMark(mark string) error {
	if mark == "" {
		return fmt.Errorf("webs[NodeTree]: mark 不能为空")
	}
	if mark == "/" {
		return fmt.Errorf("webs[NodeTree]: mark 不能是 /")
	}
	return nil
}

// AddNode 增加一个普通的节点
func (nt *NodeTree) AddNode(name, mark string, f FloorInterface, config Configer) (child *NodeTree) {
	nt.if_children = true
	child = &NodeTree{
		name:        name,
		mark:        mark,
		config:      config,
		if_children: false,
		node_type:   NODE_IS_NOMAL,
		children:    make(map[string]*NodeTree),
		floor:       f,
	}
	nt.childrenMap()[mark] = child
	return child
}

// AddDoor 增加一个节点Door
func (nt *NodeTree) AddDoor(name, mark string, f FloorDoorInterface, config Configer) (child *NodeTree) {
	nt.if_children = true
	child = &NodeTree{
		name:        name,
		mark:        mark,
		config:      config,
		if_children: false,
		node_type:   NODE_IS_DOOR,
		door:        f,
		children:    make(map[string]*NodeTree),
	}
	nt.childrenMap()[mark] = child
	return child
}

// AddStatic 增加一个处理静态文件的节点，candir为是否可以列出目录。
// path是相对于static的目录。
func (nt *NodeTree) AddStatic(mark, path string, candir bool) {
	nt.if_children = true
	child := &NodeTree{
		name:        mark,
		mark:        mark,
		if_children: false,
		node_type:   NODE_IS_STATIC,
		children:    make(map[string]*NodeTree),
		floor: &StaticFileFloor{
			path:   path,
			candir: candir,
		},
	}
	nt.childrenMap()[mark] = child
}

// AddEmpty 增加一个空节点
func (nt *NodeTree) AddEmpty(name, mark string) (child *NodeTree) {
	nt.if_children = true
	child = &NodeTree{
		name:        name,
		mark:        mark,
		if_children: false,
		node_type:   NODE_IS_EMPTY,
		floor:       &EmptyFloor{},
		children:    make(map[string]*NodeTree),
	}
	nt.childrenMap()[mark] = child
	return child
}

// （此方法不需要手动调用）找到现在需要去运行的Floor，
// 如果找到了则返回的NodeTree为找到的NodeTree，如果找不到，则返回的是能找到的最后一个的NodeTree。
func (nt *NodeTree) getRunFloor(rt Runtime) (nnt *NodeTree, rtn Runtime, nothing bool) {
	if len(rt.NowRoutePath) == 0 {
		// 没有剩余路径，就在当前节点停下
		rt.MyConfig = nt.config
		return nt, rt, false
	}
	nnt, ntok := nt.children[rt.NowRoutePath[0]]
	if ntok == false || nnt == nil {
		// 如果找不到，就启动nothing，最终也就是走404
		rt.MyConfig = nt.config
		return nt, rt, true
	}
	rt.NowRoutePath = rt.NowRoutePath[1:]      //先将总的请求减去一个
	rt.RealNode = rt.RealNode + "/" + nnt.mark //将RealNode修改掉
	if nnt.if_children == false || len(rt.NowRoutePath) == 0 {
		//如果新的节点没有子节点存在，或者NowRoutePath已经为空，则不再继续下面的操作
		rt.MyConfig = nnt.config
		return nnt, rt, false
	}
	return nnt.getRunFloor(rt)
}
