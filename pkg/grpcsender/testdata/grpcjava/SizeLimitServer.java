// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import io.grpc.MethodDescriptor;
import io.grpc.Server;
import io.grpc.ServerServiceDefinition;
import io.grpc.Status;
import io.grpc.netty.shaded.io.grpc.netty.NettyServerBuilder;
import io.grpc.stub.ServerCalls;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.InetSocketAddress;

// The transport itself refuses requests above 32 bytes, before the handler.
// Two small selectors exercise a big reply and an ordinary capacity refusal.
class SizeLimitServer {
    public static void main(String[] args) throws Exception {
        var bytes = new MethodDescriptor.Marshaller<byte[]>() {
            public InputStream stream(byte[] value) { return new ByteArrayInputStream(value); }
            public byte[] parse(InputStream input) {
                try { return input.readAllBytes(); }
                catch (IOException e) { throw new UncheckedIOException(e); }
            }
        };
        var method = MethodDescriptor.<byte[], byte[]>newBuilder()
            .setFullMethodName("interop.Size/Check")
            .setType(MethodDescriptor.MethodType.UNARY)
            .setRequestMarshaller(bytes).setResponseMarshaller(bytes).build();
        var service = ServerServiceDefinition.builder("interop.Size")
            .addMethod(method, ServerCalls.asyncUnaryCall((request, observer) -> {
                if (request.length == 2) {
                    observer.onError(Status.RESOURCE_EXHAUSTED.withDescription("queue full").asRuntimeException());
                    return;
                }
                observer.onNext(new byte[request.length == 1 ? 65 : 64]);
                observer.onCompleted();
            })).build();
        Server server = NettyServerBuilder.forAddress(new InetSocketAddress("127.0.0.1", 0))
            .maxInboundMessageSize(32).addService(service).build().start();
        try {
            System.out.println(server.getPort());
            System.out.flush();
            System.in.read();
        } finally {
            server.shutdownNow().awaitTermination();
        }
    }
}
