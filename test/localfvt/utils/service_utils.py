import time

def wait_for_services(*services, timeout=30):
    """Wait for services to be ready."""
    for _ in range(timeout):
        try:
            if all(service.is_ready() for service in services):
                return
        except Exception:
            pass
        time.sleep(1)
