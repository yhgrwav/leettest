# Message-size boundaries against grpc-java

This opt-in functional test starts its own Java Netty server on a random
IPv4 loopback port, sends four sequential unary calls through the Go sender,
then stops the server. No generated stubs, load scheduler or external targets
are involved. It is not part of the default Go suite.

To reproduce from the repository root, put a Java 11+ JDK on PATH and set
`LEETTEST_GRPC_JAVA_CLASSPATH` to an existing trusted classpath containing
`io.grpc:grpc-netty-shaded`, `io.grpc:grpc-stub` and their runtime dependencies.
The observed server used grpc-java 1.73.0. No jars are bundled or fetched by
the test.

```sh
go test -tags=grpcjava ./pkg/grpcsender -run '^TestJavaMessageSizeLimits$' -count=1 -v
```

| Request | Independent condition | Expected outcome |
|---|---|---|
| 32 bytes | Fits the 32-byte server limit; 64-byte reply fits the client limit | Success |
| 33 bytes | Java transport refuses it before the handler runs | Request error, target RESOURCE_EXHAUSTED |
| 1 byte | Handler sends 65 bytes; client limit is 64 | Bad response, client RESOURCE_EXHAUSTED |
| 2 bytes | Handler refuses due to capacity, with "queue full" | Overload, target RESOURCE_EXHAUSTED |

The transport-refusal case is a **known failing assertion**: the target's
size rejection is currently reported as overload. The same status code can
also mean actual overload, as the fourth case demonstrates. No Python or C++
server is exercised; Java transport wording is not a cross-language contract.
