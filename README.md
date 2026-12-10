# go-validator

go-validator 提供可直接调用的 Go 泛型校验函数，也能根据结构体字段的 `validate` 标签生成 `Valid() error` 方法。生成器通过反射读取类型和标签，生成的方法在运行时直接访问字段。

## 直接校验一个值

最低支持 Go 1.26.0。Go 1.27 及以上版本编译生成器时，会自动使用 `strings.CutLast` 提取导入路径末段，无需手动设置构建标签。

下面的示例可以保存为仓库外的 `/tmp/validator-example.go`，在仓库根目录执行 `go run /tmp/validator-example.go`。

```go
package main

import (
	"fmt"

	"github.com/iDigimon/go-validator"
)

func main() {
	checkID := validator.Range(1, 64)
	fmt.Println(checkID(64)) // <nil>
	fmt.Println(checkID(65)) // value out of range [1, 64]
}
```

### Go 校验函数

下表省略了 `validator.` 前缀，示例均返回 `nil`。多数函数先接收规则参数，再返回可复用的校验函数，如上例的 `checkID`。`CheckNotBlank` 可以直接接收待校验的值。字符串格式校验另见[正则预设](#正则预设)。

| 调用示例 | 通过条件 |
| --- | --- |
| `Lt(10)(9)`、`Lte(10)(10)` | 值分别小于、小于等于上限。 |
| `Gt(0)(1)`、`Gte(0)(0)` | 值分别大于、大于等于下限。 |
| `Equal("ok")("ok")` | 值等于给定值。与上述比较函数一样，支持整数、浮点数、字符串及其命名类型。 |
| `Range(1, 64)(64)` | 值落在包含两端的闭区间内。支持与 `Equal` 相同的类型。 |
| `OneOf("a", "b")("a")`、`NotIn(0, 1)(2)` | 值分别属于、不属于候选集合。元素类型须满足 `comparable`。 |
| `Length[string](3, 3)("京")` | `len(v)` 在闭区间内。字符串按字节计数，上下限相同可校验精确长度。 |
| `LengthMap[map[string]int](0, 2)(nil)` | map 条目数在闭区间内。支持任意键值类型及命名 map，nil map 的长度为零。 |
| `NotNil[int]()(new(int))` | `NotNil[T]` 要求传入的 `*T` 指针非 nil，即使它指向零值也能通过。 |
| `NotBlank[int]()(1)`、`CheckNotBlank(1)` | 可比较的值与其类型的零值不同。前者生成可复用的规则，后者从实参推断类型并立即校验。 |
| `NotBlankSlice[[]int]()([]int{0})`、`NotBlankMap[map[string]int]()(map[string]int{"a": 0})` | 切片或 map 至少有一个元素。元素本身可以是零值。 |
| `StartsWith("京")("京城")`、`EndsWith(".pdf")("a.pdf")` | 字符串具有给定的字面前缀或后缀，区分大小写。 |
| `Regexp(regexp.MustCompile("^[A-Z]+$"))("OK")` | 使用标准库 `regexp` 编译的表达式匹配字符串。`Regexp` 调用 `MatchString`，需要整串匹配时可使用 `^` 和 `$`。 |

`Length[T]` 的 `Countable` 约束接受底层类型为 `string`、`[]any`、`map[any]any`、`chan any` 或 `[0]any` 的类型。字段上的 `Length` 标签可用于任意元素类型的切片、数组、map 和 channel，也可用于字符串。

## 用标签校验结构体

[示例模型](schema/user.go)中的三个字段展示了范围、枚举和指针校验。

```go
type User struct {
	UserID int64  `validate:"Range(min=1,max=64)"`
	Sex    int8   `validate:"OneOf(0,1,2)"`
	Age    *int64 `validate:"NotNil"`
}
```

[生成脚本](schema/generate.go)调用 `gen.WriteFile("user_validate.gen.go", reflect.TypeFor[schema.User]())`。生成后调用 `user.Valid()` 即可。字段按声明顺序检查，成功返回 `nil`，首次失败返回带 Go 字段路径和规则的错误，例如 `User.UserID: Range(min=1,max=64)`。嵌套结构体、数组、切片元素和 map 值也会被遍历，路径可包含下标或键。用 `validate:"-"` 可以跳过整个字段及其子树。

需要将模型传给 `validator.Validator` 接口时，可像示例中的 `User` 一样实现 `Validate() error`，在方法体内调用 `return u.Valid()`。[示例实现](schema/user_validate.go)

在仓库根目录运行 `go generate ./schema` 更新示例，再运行 `go test ./...` 验证生成结果。

### 命令行生成

在仓库根目录执行下面的命令可更新示例。首次生成可以省略 `--overwrite`。

```sh
go run main.go --in ./schema/user.go --out ./schema/user_validate.gen.go --package schema --overwrite
```

| 参数 | 作用 |
| --- | --- |
| `--in` | 必填。读取一个属于 Go 包的源码文件，为其中定义的非泛型结构体生成 `Valid() error`。 |
| `--out` | 输出到输入文件所在目录，默认文件名为 `<输入文件名去掉 .go>_validate.gen.go`。 |
| `--package` | 指定预期的包名。默认从输入文件推断，显式指定时必须与输入包一致。 |
| `--overwrite` | 允许更新已有输出中的 `Valid` 方法，保留其他声明。默认遇到已有输出会报错。 |

要把方法写回模型源文件，将 `--out` 和 `--in` 设为同一路径，并加上 `--overwrite`。例如，下面的命令会更新 `model.go` 中已有的 `Valid()` 方法（包括手写实现），并为缺少该方法的结构体追加实现。

```sh
go run main.go --in ./model.go --out ./model.go --overwrite
```

结构体改名或移除后，再次使用 `--overwrite` 会清理对应的旧方法。生成文件继承模型的构建标签和平台文件名约束。如果某个结构体已在同一构建配置的其他文件中声明了 `Valid`，命令会报告该文件的位置。

### 标签规则

以下规则可写入字段的 `validate` 标签。`Lt`、`Lte`、`Gt`、`Gte` 和 `Equal` 仅提供 Go 函数。`Range`、`OneOf` 和 `NotIn` 用于数值字段时，参数使用十进制 `int64` 整数字面量，并且必须能由字段类型精确表示。

| 规则示例 | 校验条件 |
| --- | --- |
| `Range(min=1,max=64)`、`Range(min='aa',max='bb')` | 数值或字符串位于闭区间内。字符串按 Go 的字典序比较。 |
| `Length(4)`、`Length(min=1)`、`Length(min=1,max=10)` | 按 Go 的 `len` 校验精确长度、下限或闭区间。字符串按字节计数。 |
| `OneOf(0,1,2)`、`NotIn('guest','bot')` | `OneOf` 接受集合中的值，`NotIn` 接受集合外的值。同一列表使用整数或字符串。 |
| `NotNil`、`NotNil()` | 指针、切片、map、接口、channel、函数或 `unsafe.Pointer` 非 nil。已分配的空切片也能通过。 |
| `NotBlank`、`NotBlank()` | 切片和 map 至少有一个元素，其他受支持的可比较类型须与零值不同。空格字符串可以通过。 |
| `StartsWith('京')`、`EndsWith('.pdf')` | 按字面值匹配前缀或后缀，区分大小写。 |
| `Regexp(Email)` | 字符串完整匹配指定的正则预设。预设名称忽略大小写，完整列表见下表。 |

用 `!` 对紧随其后的规则或括号分组取反。例如，`validate:"!NotNil"` 要求字段为 `nil`，`validate:"!(StartsWith('tmp') || EndsWith('.bak'))"` 要求字符串既没有 `tmp` 前缀，也没有 `.bak` 后缀。

用 `and` / `&&`、`or` / `||` 组合规则。两类运算符都比 `!` 优先级低，彼此优先级相同，从左向右结合。比如 `A or B and C` 的分组是 `(A or B) and C`。混合使用时可显式写出括号，如 `validate:"NotBlank && (StartsWith('京') || EndsWith('.pdf'))"`。可用 `validator.Parse` 单独解析标签表达式，语法错误会报告从 1 开始的字节位置。生成器还会检查规则是否适用于字段类型。

### 正则预设

每个预设都有同名的 Go 函数和以 `Pattern` 结尾的字符串常量。例如，`validator.IPv4()("192.0.2.1")` 返回 `nil`，`validator.IPv4Pattern` 可用于复用正则表达式。

| Go 函数 | 字段标签 | 接受的格式 |
| --- | --- | --- |
| `Email()` | `Regexp(Email)` | 常见 ASCII 邮箱地址，如 `first.last+tag@example.com`。域名至少包含一个点。 |
| `URL()` | `Regexp(URL)` | 使用 ASCII 主机名的 HTTP/HTTPS 绝对地址，包括 `localhost` 和 IPv4 形式。可带数字端口、路径、查询参数和片段，路径中的空格写作 `%20`。 |
| `IPv4()` | `Regexp(IPv4)` | 四段点分十进制地址，每段为 0–255，多位数不能有前导零。 |
| `IPv6()` | `Regexp(IPv6)` | 裸 IPv6 地址，支持完整写法、`::` 压缩和内嵌 IPv4，如 `::ffff:192.0.2.1`。方括号、区域标识和 CIDR 前缀长度均不在匹配范围内。 |
| `Decimal()`、`Numeric()` | `Regexp(Decimal)`、`Regexp(Numeric)` | 一位或多位十进制数字 `0–9`，如 `007`。两者等价。 |
| `Binary()` | `Regexp(Binary)` | 一位或多位二进制数字 `0–1`，如 `00101`。 |
| `Octal()` | `Regexp(Octal)` | 一位或多位八进制数字 `0–7`，如 `0755`。 |
| `Hexadecimal()` | `Regexp(Hexadecimal)` | 一位或多位十六进制数字 `0–9`、`A–F` 或 `a–f`，如 `aB9F`。 |
| `ASCII()` | `Regexp(ASCII)` | 仅含 ASCII 字符，允许空串和控制字符。要求非空时可组合 `NotBlank && Regexp(ASCII)`。 |
| `Alpha()` | `Regexp(Alpha)` | 一个或多个英文字母，接受大小写。 |
| `Boolean()` | `Regexp(Boolean)` | 字符串必须为小写的 `true` 或 `false`。 |

## 测试与许可

修改标签文法或示例模型后，在仓库根目录运行 `go generate ./...` 刷新解析器和示例，再运行 `go test ./...` 验证。

本项目采用 [MIT 许可证](LICENSE)。
