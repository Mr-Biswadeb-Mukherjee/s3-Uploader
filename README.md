# s3-Uploader

![Go Version](https://img.shields.io/badge/go-1.21+-blue.svg)
![License](https://img.shields.io/badge/license-MIT-green.svg)
![Build Status](https://img.shields.io/badge/build-passing-brightgreen.svg)
![CLI](https://img.shields.io/badge/type-CLI-orange.svg)
![Maintained](https://img.shields.io/badge/maintained-yes-success.svg)

A production-grade Go CLI for uploading files to S3-compatible object storage and Google Cloud Storage through a unified, provider-agnostic interface.

---

## ✨ Highlights

- Single CLI for multi-provider object storage  
- Strong validation before execution  
- Profile-driven configuration  
- Multipart uploads with retry support  
- Environment-aware configuration  
- Deterministic and predictable behavior  

---

## 📦 Supported Providers

| Provider              | Type              |
|----------------------|-------------------|
| AWS S3               | Native            |
| Cloudflare R2        | S3-compatible     |
| Google Cloud Storage | Native            |
| MinIO                | S3-compatible     |
| Backblaze B2         | S3-compatible     |
| DigitalOcean Spaces  | S3-compatible     |
| Custom Endpoints     | S3-compatible     |

---

## 🚀 Installation

### Build from Source

```bash
go build -o s3uploader .
````

### Run

```bash
./s3uploader
```

---

## ⚡ Quick Start

### 1. Initialize Config

```bash
./s3uploader init
```

---

### 2. Configure Profile

```yaml
profiles:
  aws_s3:
    enabled: true
    access_key: ${AWS_ACCESS_KEY_ID}
    secret_key: ${AWS_SECRET_ACCESS_KEY}
    region: ap-south-1
    bucket: my-bucket
```

---

### 3. Validate

```bash
./s3uploader validate
```

---

### 4. Upload

```bash
./s3uploader upload ./file.txt
```

---

## 🧠 Architecture Overview

```
User CLI Command
        ↓
Command Parser
        ↓
Config Loader (YAML + ENV)
        ↓
Profile Resolver
        ↓
Validation Layer
        ↓
Provider Adapter (S3 / GCS)
        ↓
Upload Engine (Retry + Multipart)
        ↓
Remote Object Storage
```

---

## 🧩 Core Components

| Component        | Responsibility             |
| ---------------- | -------------------------- |
| CLI Layer        | Command parsing and flags  |
| Config Loader    | YAML + ENV resolution      |
| Validator        | Pre-flight checks          |
| Profile Manager  | Active profile selection   |
| Provider Adapter | Abstract storage providers |
| Upload Engine    | Multipart + retry handling |

---

## 🛠 Usage

### Status

```bash
./s3uploader status
```

---

### Upload with Key

```bash
./s3uploader upload ./photo.jpg images/2026/photo.jpg
```

---

### Profile Override

```bash
./s3uploader -p aws_s3 upload ./report.pdf
```

---

### Bucket Override

```bash
./s3uploader upload ./report.pdf --bucket staging-bucket
```

---

### Dry Run

```bash
./s3uploader upload ./archive.zip --dry-run
```

---

### List Objects

```bash
./s3uploader list --prefix logs/
```

---

## ⚙️ Configuration

### Default Path

```
<binary-dir>/config.yaml
```

---

### Environment Variables

```yaml
access_key: ${AWS_ACCESS_KEY_ID}
secret_key: ${AWS_SECRET_ACCESS_KEY}
```

---

### Activation Rules

A profile is active only if:

* `enabled: true`
* Required credentials are present

---

### Default Profile

Used when `--profile` is not specified.

---

### Provider Notes

**Cloudflare R2**

* Endpoint auto-derived from `account_id` if omitted

---

## 📚 Command Reference

### Commands

| Command  | Description            |
| -------- | ---------------------- |
| init     | Generate config        |
| validate | Validate setup         |
| status   | Show profile readiness |
| upload   | Upload file            |
| list     | List objects           |

---

### Global Flags

| Flag          | Description      |
| ------------- | ---------------- |
| --config      | Config path      |
| -p, --profile | Profile override |

---

### Upload Flags

| Flag         | Description     |
| ------------ | --------------- |
| -b, --bucket | Bucket override |
| --dry-run    | Simulate upload |

---

### List Flags

| Flag         | Description      |
| ------------ | ---------------- |
| -b, --bucket | Bucket override  |
| --prefix     | Filter by prefix |

---

## 🔖 Releases

### Versioning Strategy

* Semantic Versioning (SemVer)
* Format: `vMAJOR.MINOR.PATCH`

---

## 🧪 Roadmap

* Parallel uploads
* Object sync support
* Client-side encryption
* Progress indicators and metrics
* Plugin system for providers

---

## 📄 License

MIT License. See `LICENSE` for details.

---

## 👤 Author

**Biswadeb Mukherjee**

Offensive Security Specialist

