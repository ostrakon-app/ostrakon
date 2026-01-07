FROM ghcr.io/oraios/serena:latest

# Install Go and gopls for Go LSP support
ENV GO_VERSION=1.22.0
RUN curl -LO https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz \
    && tar -C /usr/local -xzf go${GO_VERSION}.linux-amd64.tar.gz \
    && rm go${GO_VERSION}.linux-amd64.tar.gz
ENV PATH="${PATH}:/usr/local/go/bin:/root/go/bin"
RUN go install golang.org/x/tools/gopls@latest

# Install TypeScript language server
RUN npm install -g typescript typescript-language-server