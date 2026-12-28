terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }

  backend "s3" {
    bucket       = "infra-lab-tfstate-389338904744"
    key          = "infra-lab/terraform.tfstate"
    region       = "us-east-2"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = "us-east-2"
}

variable "my_ip" {
  description = "Public IPv4 allowed to reach the server, e.g. 1.2.3.4"
  type        = string
}

module "app_host" {
  source = "./modules/app_host"

  my_ip = var.my_ip
  image = "ghcr.io/christakuma/infra-lab:v0.2.0"
}

output "public_ip" {
  value = module.app_host.public_ip
}

moved {
  from = aws_security_group.web
  to   = module.app_host.aws_security_group.web
}

moved {
  from = aws_vpc_security_group_ingress_rule.http_from_me
  to   = module.app_host.aws_vpc_security_group_ingress_rule.http_from_me
}

moved {
  from = aws_vpc_security_group_egress_rule.all_out
  to   = module.app_host.aws_vpc_security_group_egress_rule.all_out
}

moved {
  from = aws_iam_role.web
  to   = module.app_host.aws_iam_role.web
}

moved {
  from = aws_iam_role_policy.read_app_params
  to   = module.app_host.aws_iam_role_policy.read_app_params
}

moved {
  from = aws_iam_instance_profile.web
  to   = module.app_host.aws_iam_instance_profile.web
}

moved {
  from = aws_instance.web
  to   = module.app_host.aws_instance.web
}
