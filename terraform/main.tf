terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }
}

provider "aws" {
  region  = "us-east-2"
  profile = "tf"
}

resource "aws_s3_bucket" "lab" {
  bucket = "infra-lab-389338904744"

  tags = {
    Project = "infra-lab"
  }
}
