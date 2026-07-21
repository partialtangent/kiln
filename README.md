# kiln

Kubernetes operator that builds container images in-cluster via [kaniko](https://github.com/chainguard-forks/kaniko) and caches them in a local registry

## Why

You might find yourself in a situation where you
- want to maintain some simple Dockerfile-only private images
- don't want to rely on an external private registry
- don't want to maintain a docker registry outside k8s
- don't want to create a circular dependency on a registry deployed inside k8s

kiln avoids the circular dependency by allowing you to define the image itself, meaning the internal registry will always have a valid image to pull

## Install

```sh
# helm
helm install kiln oci://ghcr.io/partialtangent/charts/kiln -n kiln --create-namespace

# or without helm
kubectl create namespace kiln
kubectl apply -f https://github.com/partialtangent/kiln/releases/latest/download/install.yaml
```


## How it works

Create an `Image` resource. Optionally, set `autoRebuild` to automatically rebuild whenever the base image updates.

```yaml
apiVersion: kiln.partialtangent.dev/v1
kind: Image
metadata:
  name: tools
spec:
  from: alpine:latest
  instructions:
    - RUN apk add --no-cache curl jq
  autoRebuild: true
```

```
$ kubectl get images
NAME    IMAGE                                                     PHASE   AGE
tools   registry.kiln.svc.cluster.local:5000/tools:990331e11ec6   Ready   3m
```

Then reference `status.image` in a pod spec:

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: debug
spec:
  containers:
    - name: debug
      image: registry.kiln.svc.cluster.local:5000/tools:latest
      command: ["sleep", "infinity"]
```
