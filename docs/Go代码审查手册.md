# Go 代码审查手册

## 常见 Bug 模式

### 空指针解引用
```go
// ❌ 危险
var s *string
fmt.Println(*s) // panic

// ✅ 安全
if s != nil {
    fmt.Println(*s)
}
```

### 闭包捕获循环变量（Go <1.22）
```go
// ❌ 危险
for _, v := range items {
    go func() {
        fmt.Println(v) // 所有 goroutine 可能看到同一个 v
    }()
}

// ✅ 修复（Go <1.22）
for _, v := range items {
    v := v // 创建副本
    go func() {
        fmt.Println(v)
    }()
}
```

### goroutine 泄漏
```go
// ❌ 危险：goroutine 在 channel 发送阻塞时永远不会退出
ch := make(chan int)
go func() {
    ch <- 42 // 如果没人读取，永远阻塞
}()

// ✅ 安全：使用带缓冲 channel 或 context 控制生命周期
ch := make(chan int, 1)
// 或使用 context
ctx, cancel := context.WithTimeout(context.Background(), time.Second)
defer cancel()
```

## 代码组织规范

### 包命名与结构
- 包名小写单数，不用下划线或混合大小写
- 避免 `utils`、`common`、`base` 等泛化包名
- 遵循 Go 标准 `internal` 布局

### 错误处理
- 永远不要忽略 error 返回值（用 `_` 接收属于显式忽略，需注释说明）
- 错误消息首字母小写，不以标点结尾
- 使用 `fmt.Errorf("wrap: %w", err)` 包装错误
- 避免裸 panic，除非初始化阶段不可恢复的错误

### 接口设计
- 接口定义在消费方，不在生产方
- 小型接口优于大型接口（推荐 1-3 个方法）
- 接受接口，返回结构体

## 性能最佳实践

- slice 预分配：`make([]T, 0, expectedLen)`
- map 预分配：`make(map[K]V, expectedLen)`
- 使用 `strings.Builder` 替代字符串拼接
- 避免在热路径中使用 `fmt.Sprintf`（考虑 `strconv`）
- 对象池（`sync.Pool`）用于高频分配对象

## 安全审查要点

- 用户输入必须校验长度和格式
- SQL 查询必须使用参数化查询，不应拼接字符串
- 文件路径操作需防止路径穿越
- HTTP 请求需限制超时时间
- 日志不能打印密码、令牌等敏感信息
