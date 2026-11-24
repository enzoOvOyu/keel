FROM python:3.12-slim-bookworm
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
RUN mkdir -p /state && chown 1000:1000 /state
COPY simulator.py /opt/provision-redfish/simulator.py
USER 1000:1000
CMD ["python3", "/opt/provision-redfish/simulator.py"]
