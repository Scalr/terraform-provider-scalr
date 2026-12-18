data "scalr_provider_configuration" "aws" {
  id = "pcfg-xxxxxxxxxx"
}

data "scalr_provider_configuration" "aws_dev" {
  name = "aws_dev"
}

data "scalr_provider_configuration" "azure" {
  provider_name = "azurerm"
}

output "aws_role_arn" {
  value = data.scalr_provider_configuration.aws.aws[0].role_arn
}
