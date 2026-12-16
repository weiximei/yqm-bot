// Package assetyaml 校验测试资产源文件，并在修改定义时保留原有 YAML 节点的注释和顺序。
package assetyaml

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	// Structured 为包含显式身份的结构化资产版本。
	Structured = 2
	// Version 保留旧的无身份格式。
	Version = 1
	// MaxBytes 限制单份源文件的 UTF-8 字节数。
	MaxBytes = 512 * 1024
)

// file 将工作台的定义字段平铺到有版本的 YAML 文档。
type file[T any] struct {
	Version int `yaml:"schemaVersion"` // 解析前校验的源文件版本。
	Body    T   `yaml:",inline"`       // 领域调用方提供用例字段与类型。
}

// Schema 返回严格校验后的版本号，供调用方选择领域结构。
// 例如 version, err := assetyaml.Schema(text)。
func Schema(source string) (int, error) {
	root, err := parse(source)
	if err != nil {
		return 0, err
	}
	v := field(root.Content[0], "schemaVersion")
	if v != nil && v.ShortTag() == "!!int" {
		switch v.Value {
		case "1":
			return Version, nil
		case "2":
			return Structured, nil
		}
	}
	return 0, errors.New("YAML 须使用 schemaVersion: 1 或 2")
}

// Decode 读取一份非空、单文档的 UTF-8 用例，拒绝扩展标签、别名和未知字段。
//
//	definition, err := assetyaml.Decode[Definition](source)
func Decode[T any](source string) (T, error) {
	document, err := parse(source)
	if err == nil {
		return decode[T](source, document)
	}
	var empty T
	return empty, err
}

// Merge 将已校验的资产字段写回原 YAML。sequenceField 指定维护注释的有序字段，order 按新顺序提供旧下标，-1 表示新建。
// 省略下标时按内容、名称或引用 ID 配对，供旧客户端和后台修订使用。
//
//	source, err := assetyaml.Merge(existingSource, definition, "steps", []int{1, 0, -1})
func Merge[T any](source string, definition T, sequenceField string, order []int) (string, error) {
	return MergeVersion(source, definition, sequenceField, order, Version)
}

// MergeVersion 按指定版本合并节点，保留原有注释。示例见 Merge。
func MergeVersion[T any](source string, definition T, sequenceField string, order []int, version int) (string, error) {
	var desired yaml.Node
	if err := desired.Encode(file[T]{version, definition}); err != nil {
		return "", err
	}
	result := &desired
	if source != "" {
		prior, err := parse(source)
		if err != nil {
			return "", err
		}
		if _, err := decode[T](source, prior); err != nil {
			return "", err
		}
		if equalNode(prior.Content[0], &desired) && sameOrder(order, field(&desired, sequenceField)) {
			return source, nil
		}
		if err := mergeMapping(prior.Content[0], &desired, sequenceField, order); err != nil {
			return "", err
		}
		result = prior
	}
	var output bytes.Buffer
	encoder := yaml.NewEncoder(&output)
	encoder.SetIndent(2)
	if err := encoder.Encode(result); err != nil {
		return "", err
	}
	if err := encoder.Close(); err != nil {
		return "", err
	}
	if output.Len() > MaxBytes {
		return "", errors.New("YAML 源文件超过大小上限")
	}
	return output.String(), nil
}

// sameOrder 判断明确的步骤来源是否保持原顺序。
func sameOrder(order []int, steps *yaml.Node) bool {
	if order != nil && (steps == nil || len(steps.Content) != len(order)) {
		return false
	}
	for i, index := range order {
		if i != index {
			return false
		}
	}
	return true
}

// parse 检查文档的结构，先拒绝多文档和可能改变节点归属的特性。
func parse(source string) (*yaml.Node, error) {
	if len(source) > MaxBytes || !utf8.ValidString(source) {
		return nil, errors.New("YAML 源文件须为不超过 512 KiB 的 UTF-8 文本")
	}
	decoder := yaml.NewDecoder(strings.NewReader(source))
	var root, extra yaml.Node
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("YAML 语法错误: %w", err)
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode || decoder.Decode(&extra) != io.EOF {
		return nil, errors.New("用例 YAML 须为单个映射文档")
	}
	if err := checkNode(root.Content[0]); err != nil {
		return nil, err
	}
	return &root, nil
}

// checkNode 限制节点为普通映射、序列及标量，避免注释落到隐式合并项上。
func checkNode(node *yaml.Node) error {
	if node.Anchor != "" || node.Kind == yaml.AliasNode || node.Style&yaml.TaggedStyle != 0 || node.ShortTag() == "!!merge" {
		return fmt.Errorf("第 %d 行不支持 YAML 锚点、别名、自定义标签或合并键", node.Line)
	}
	for _, child := range node.Content {
		if err := checkNode(child); err != nil {
			return err
		}
	}
	return nil
}

// decode 由领域类型校验已确认结构的文档，禁止未知字段和重复键。
func decode[T any](source string, document *yaml.Node) (T, error) {
	var result file[T]
	version := field(document.Content[0], "schemaVersion")
	if version == nil || version.ShortTag() != "!!int" || (version.Value != "1" && version.Value != "2") {
		return result.Body, errors.New("YAML 须使用 schemaVersion: 1 或 2")
	}
	decoder := yaml.NewDecoder(strings.NewReader(source))
	decoder.KnownFields(true)
	if err := decoder.Decode(&result); err != nil {
		return result.Body, fmt.Errorf("YAML 字段无效: %w", err)
	}
	return result.Body, nil
}

// field 查找映射值，缺少字段时返回 nil。
func field(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// mergeMapping 沿用已有字段位置，新增字段排在尾部。有序字段使用界面给出的节点对应关系。
func mergeMapping(old, desired *yaml.Node, sequenceField string, order []int) error {
	var content []*yaml.Node
	for i := 0; i < len(old.Content); i += 2 {
		key, value := old.Content[i], old.Content[i+1]
		replacement := field(desired, key.Value)
		if replacement == nil {
			continue
		}
		if key.Value == sequenceField && value.Kind == yaml.SequenceNode {
			if err := mergeSequence(value, replacement, order); err != nil {
				return err
			}
		} else if err := mergeValue(value, replacement); err != nil {
			return err
		}
		content = append(content, key, value)
	}
	for i := 0; i < len(desired.Content); i += 2 {
		if field(old, desired.Content[i].Value) == nil {
			content = append(content, desired.Content[i:i+2]...)
		}
	}
	old.Content = content
	return nil
}

// mergeSequence 把保留条目的 YAML 节点移动到新位置，同步更新其字段。
func mergeSequence(old, desired *yaml.Node, order []int) error {
	if order == nil {
		order = matchEntries(old.Content, desired.Content)
	}
	if len(order) != len(desired.Content) {
		return errors.New("条目顺序与 YAML 定义不一致")
	}
	used := make(map[int]bool, len(order))
	content := make([]*yaml.Node, 0, len(order))
	for i, from := range order {
		node := desired.Content[i]
		if from != -1 {
			if from < 0 || from >= len(old.Content) || used[from] {
				return errors.New("条目与 YAML 节点的对应关系无效")
			}
			used[from] = true
			prior := old.Content[from]
			if err := mergeValue(prior, node); err != nil {
				return err
			}
			node = prior
		}
		content = append(content, node)
	}
	old.Content = content
	return nil
}

// matchEntries 优先按完整内容匹配，再按步骤名称或环节用例 ID 匹配。
func matchEntries(old, desired []*yaml.Node) []int {
	order := make([]int, len(desired))
	used := make([]bool, len(old))
	for i := range order {
		order[i] = -1
	}
	for _, match := range []func(*yaml.Node, *yaml.Node) bool{equalNode, sameEntryIdentity} {
		for i, node := range desired {
			if order[i] != -1 {
				continue
			}
			for j, prior := range old {
				if !used[j] && match(prior, node) {
					used[j], order[i] = true, j
					break
				}
			}
		}
	}
	return order
}

// sameEntryIdentity 优先按 V2 成员和步骤身份保留注释，V1 步骤沿用名称。
func sameEntryIdentity(a, b *yaml.Node) bool {
	for _, key := range []string{"memberId", "id", "name"} {
		left, right := field(a, key), field(b, key)
		if left != nil && right != nil && left.Value != "" {
			return left.Value == right.Value
		}
	}
	return false
}

// mergeValue 更新字段值，附在该字段的行前、行尾和尾部注释随之保留。
func mergeValue(old, desired *yaml.Node) error {
	if equalNode(old, desired) {
		return nil
	}
	if old.Kind == yaml.MappingNode && desired.Kind == yaml.MappingNode {
		return mergeMapping(old, desired, "", nil)
	}
	if old.Kind == yaml.SequenceNode && desired.Kind == yaml.SequenceNode {
		return mergeSequence(old, desired, nil)
	}
	head, line, foot := old.HeadComment, old.LineComment, old.FootComment
	*old = *desired
	old.HeadComment, old.LineComment, old.FootComment = head, line, foot
	return nil
}

// equalNode 对照字段值，忽略注释、引号与映射键的顺序。
func equalNode(a, b *yaml.Node) bool {
	var left, right any
	return a.Decode(&left) == nil && b.Decode(&right) == nil && reflect.DeepEqual(left, right)
}
