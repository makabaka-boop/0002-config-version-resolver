# Evaluation Dockerfile: single-stage, retains the full Go toolchain so the
# model can edit, compile and test inside the container.
FROM golang:1.22

WORKDIR /app

# Pre-download dependencies so the container can build offline.
COPY go.mod go.sum ./
RUN go mod download

# Copy all project files.
COPY . .

# Warm the build cache (does not remove sources; the model can still edit freely).
RUN go build ./...

# Start an interactive shell.
CMD ["bash"]
