variable "my_ip" {
  description = "Public IPv4 allowed to reach the server, e.g. 1.2.3.4"
  type        = string
}

variable "image" {
  description = "Container image to run, e.g. ghcr.io/owner/app:v1.0.0"
  type        = string
}

variable "instance_type" {
  description = "EC2 instance type"
  type        = string
  default     = "t3.micro"
}
