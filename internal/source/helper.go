package source

import (
	"golang.org/x/net/html"
)

func Walk(node *html.Node, condition func(*html.Node) bool) []*html.Node {
	if node == nil {
		return nil
	}
	var nodes []*html.Node
	if condition(node) {
		nodes = append(nodes, node)
	}
	nodes = append(nodes, Walk(node.FirstChild, condition)...)
	nodes = append(nodes, Walk(node.NextSibling, condition)...)

	return nodes
}
