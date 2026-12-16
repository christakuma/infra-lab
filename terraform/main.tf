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

# Your home IP, set in terraform.tfvars (gitignored, so it never reaches GitHub)
variable "my_ip" {
  description = "Public IPv4 allowed to reach the server, e.g. 1.2.3.4"
  type        = string
}

# DATA SOURCE: reads something that already exists, creates nothing.
# AWS publishes the newest Amazon Linux 2023 image ID at this public path.
data "aws_ssm_parameter" "al2023" {
  name = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-x86_64"
}

# Firewall for the instance. No vpc_id = default VPC.
resource "aws_security_group" "web" {
  name        = "infra-lab-web"
  description = "infra-lab: HTTP from my IP only"
}

# In: port 80, from exactly one address (/32)
resource "aws_vpc_security_group_ingress_rule" "http_from_me" {
  security_group_id = aws_security_group.web.id
  ip_protocol       = "tcp"
  from_port         = 80
  to_port           = 80
  cidr_ipv4         = "${var.my_ip}/32"
}

# Out: everything. Terraform removes AWS's default allow-all egress rule,
# so without this the instance can't download Docker or pull images.
resource "aws_vpc_security_group_egress_rule" "all_out" {
  security_group_id = aws_security_group.web.id
  ip_protocol       = "-1" # all protocols, all ports
  cidr_ipv4         = "0.0.0.0/0"
}

resource "aws_instance" "web" {
  ami                    = data.aws_ssm_parameter.al2023.value
  instance_type          = "t3.micro"
  vpc_security_group_ids = [aws_security_group.web.id] # implicit dependency: SG is created first

  # Runs ONCE, on first boot (cloud-init). Editing it later does nothing to a
  # running instance, so replace the instance whenever the script changes.
  user_data                   = <<-EOF
    #!/bin/bash
    dnf install -y docker
    systemctl enable --now docker
    docker run -d --restart unless-stopped -p 80:80 nginx:1.27
  EOF
  user_data_replace_on_change = true

  tags = {
    Name    = "infra-lab-web"
    Project = "infra-lab"
  }
}

output "public_ip" {
  value = aws_instance.web.public_ip
}
