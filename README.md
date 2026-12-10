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

规则函数可以复用。直接调用 Go API 时还可以使用 `Lt`、`Lte`、`Gt`、`Gte`、`Equal` 和接收已编译正则表达式的 `Regexp`。标签支持的规则见下表。

邮箱和网址可以直接使用 `validator.Email()` 和 `validator.URL()` 返回的预编译校验函数。要在其他正则中复用相同的模式，可以引用字符串常量 `validator.EmailPattern` 和 `validator.URLPattern`，两者都匹配整个输入。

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

| 规则示例 | 校验条件 |
| --- | --- |
| `Range(min=1,max=64)`、`Range(min='aa',max='bb')` | 数值或字符串位于闭区间内。字符串按 Go 的字典序比较。 |
| `Length(4)`、`Length(min=1)`、`Length(min=1,max=10)` | 按 Go 的 `len` 校验精确长度、下限或闭区间。字符串按字节计数。 |
| `OneOf(0,1,2)`、`NotIn('guest','bot')` | `OneOf` 接受集合中的值，`NotIn` 接受集合外的值。同一列表使用整数或字符串。 |
| `NotNil` | 要求可为 nil 的字段有值。例如已分配的空切片也能通过。 |
| `NotBlank` | 切片和 map 至少有一个元素，其他受支持的可比较类型须与零值不同。空格字符串可以通过。 |
| `StartsWith('京')`、`EndsWith('.pdf')` | 按字面值匹配前缀或后缀，区分大小写。 |
| `Regexp(Email)` | 常见 ASCII 邮箱地址，如 `first.last+tag@example.com`。域名至少包含一个点。 |
| `Regexp(URL)` | 使用 ASCII 主机名的 HTTP/HTTPS 绝对地址，包括 `localhost` 和 IPv4 形式。可带数字端口、路径、查询参数和片段，路径中的空格写作 `%20`。 |

用 `!` 对紧随其后的规则或括号分组取反。例如，`validate:"!NotNil"` 要求字段为 `nil`，`validate:"!(StartsWith('tmp') || EndsWith('.bak'))"` 要求字符串既没有 `tmp` 前缀，也没有 `.bak` 后缀。

用 `and` / `&&`、`or` / `||` 组合规则。两类运算符都比 `!` 优先级低，彼此优先级相同，从左向右结合。比如 `A or B and C` 的分组是 `(A or B) and C`。混合使用时可显式写出括号，如 `validate:"NotBlank && (StartsWith('京') || EndsWith('.pdf'))"`。可用 `validator.Parse` 单独解析标签表达式，语法错误会报告从 1 开始的字节位置。生成器还会检查规则是否适用于字段类型。

## 测试与许可

修改标签文法或示例模型后，在仓库根目录运行 `go generate ./...` 刷新解析器和示例，再运行 `go test ./...` 验证。

本项目采用 [MIT 许可证](LICENSE)。
