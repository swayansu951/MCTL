import os
import time
import random
import psutil
import asyncio
from pydantic import BaseModel
from fastapi import FastAPI, HTTPException
from fastapi.responses import JSONResponse

app = FastAPI(title="inference-api")

# we initialize some fake models with fake latencies
Models = {
    "nlp/small" : {"base" : 0.2, "per_item" : 0.04},
    "nlp/large" : {"base" : 0.04, "per_item" : 0.08},
}

proc = psutil.Process(os.getpid())
proc.cpu_percent(None)

# to make the type static
class PredictRequest(BaseModel):
    model : str
    inputs : list[str]

@app.get("/health")
def health():
    return {"status" : "ok"}

@app.get("/stats")
def stats():
    return {
        "rss_mb" : proc.memory_info().rss / 1024**2,
        "cpu_percent" : proc.cpu_percent(None),
    }

#  how can a go func call a python func? web is the standard clean answer rather than embedding a runtime or cgo  
# this will show the result in the terminal through this because the python can not interact directly to Go 
#  when we run a model from any web we can see the actual cpu and memory uses 
seen_models = set()
@app.post("/v1/predict")
async def predict(pr: PredictRequest):
    cfg = Models.get(pr.model)

    if cfg is None:
        raise HTTPException(status_code=404, detail=f"Unkown model input : {pr.model}")
    
    if pr.model not in seen_models:
        if len(seen_models) > 2:
            raise HTTPException(status_code=400, detail="more than 2 models are been not allowed in this current verison:(")
        seen_models.add(pr.model)

    t0 = time.perf_counter()

    latency = cfg['base'] + cfg['per_item'] * len(pr.inputs)
    await asyncio.sleep(latency * random.uniform(0.9, 1.3)) # simulate compute fake (asume as model)
    compute_ms = (time.perf_counter() - t0) * 1000

    return JSONResponse(
        content={"model" : pr.model, "predictions" : ["positive"] * len(pr.inputs)},
        headers={"X-Interface-Time-Ms" : f"{compute_ms:.3f}"},
    )
