FROM amazon/aws-cli:latest

COPY demo-app/local.sh /local.sh

ENTRYPOINT ["/bin/bash", "/local.sh"]
