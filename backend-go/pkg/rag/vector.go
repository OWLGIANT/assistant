// Package rag 检索包内部工具：向量转换。
package rag

import "github.com/pgvector/pgvector-go"

func toVector(v []float32) pgvector.Vector {
	return pgvector.NewVector(v)
}
