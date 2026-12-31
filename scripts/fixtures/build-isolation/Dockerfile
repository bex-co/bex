# The proof image of scripts/verify-build-isolation.sh: it builds only where
# check.sh, one of the build's own RUN steps, reaches nothing a build may not.
FROM busybox:1.37.0@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028
COPY check.sh /check.sh
RUN sh /check.sh && touch /m59-proof
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/"]
