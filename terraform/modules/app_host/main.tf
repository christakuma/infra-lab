terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
    }
  }
}

data "aws_ssm_parameter" "al2023" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-x86_64"
}

data "aws_caller_identity" "current" {}

locals {
  param_arn_prefix = "arn:aws:ssm:us-east-2:${data.aws_caller_identity.current.account_id}:parameter/infra-lab"
}

resource "aws_security_group" "web" {
  name        = "infra-lab-web"
  description = "infra-lab: HTTP from my IP only"
}

resource "aws_vpc_security_group_ingress_rule" "http_from_me" {
  security_group_id = aws_security_group.web.id
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
  cidr_ipv4         = "${var.my_ip}/32"
}

resource "aws_vpc_security_group_egress_rule" "all_out" {
  security_group_id = aws_security_group.web.id
  ip_protocol       = "-1"
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_iam_role" "web" {
  name = "infra-lab-web"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect    = "Allow"
        Principal = { Service = "ec2.amazonaws.com" }
        Action    = "sts:AssumeRole"
      }
    ]
  })
}

resource "aws_iam_role_policy" "read_app_params" {
  name = "read-app-params"
  role = aws_iam_role.web.name

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Action = "ssm:GetParameter"
        Resource = [
          "${local.param_arn_prefix}/ghcr-token",
          "${local.param_arn_prefix}/api-token",
        ]
      }
    ]
  })
}

resource "aws_iam_instance_profile" "web" {
  name = "infra-lab-web"
  role = aws_iam_role.web.name
}

resource "aws_instance" "web" {
  ami                    = data.aws_ssm_parameter.al2023.value
  instance_type          = var.instance_type
  vpc_security_group_ids = [aws_security_group.web.id]
  iam_instance_profile   = aws_iam_instance_profile.web.name

  user_data                   = <<-EOF
    #!/bin/bash
    set -euo pipefail # stop at the first failing command

    dnf install -y docker
    systemctl enable --now docker

    # Fetch the GHCR token using the instance role (no keys on the box).
    # Only the parameter NAME is in this script, never the token itself.
    GHCR_TOKEN=$(aws ssm get-parameter \
      --region us-east-2 \
      --name /infra-lab/ghcr-token \
      --with-decryption \
      --query Parameter.Value \
      --output text)

    API_TOKEN=$(aws ssm get-parameter \
      --region us-east-2 \
      --name /infra-lab/api-token \
      --with-decryption \
      --query Parameter.Value \
      --output text)

    echo "$GHCR_TOKEN" | docker login ghcr.io -u christakuma --password-stdin

    docker run -d --restart unless-stopped \
      -p 80:8080 \
      -e MESSAGE="hello from EC2" \
      -e API_TOKEN="$API_TOKEN" \
      ${var.image}

    # Remove the saved credentials from /root/.docker/config.json
    docker logout ghcr.io
  EOF
  user_data_replace_on_change = true

  tags = {
    Name    = "infra-lab-web"
    Project = "infra-lab"
  }
}
