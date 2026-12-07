"""Render an original studio still life, with real Cycles AOVs, for the README."""
import bpy
import math
import sys
from pathlib import Path
from mathutils import Vector

bpy.ops.object.select_all(action="SELECT")
bpy.ops.object.delete(use_global=False)
scene = bpy.context.scene
scene.render.engine = "CYCLES"
scene.cycles.samples = 48
scene.cycles.use_denoising = False
scene.render.resolution_x = 720
scene.render.resolution_y = 480
scene.render.resolution_percentage = 100
scene.render.film_transparent = False
scene.render.image_settings.file_format = "OPEN_EXR_MULTILAYER"
scene.render.image_settings.color_depth = "16"
scene.render.image_settings.exr_codec = "ZIP"
scene.view_settings.view_transform = "Standard"

def material(name, color, metal=0, rough=.35):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    p = m.node_tree.nodes.get("Principled BSDF")
    p.inputs["Base Color"].default_value = (*color, 1)
    p.inputs["Metallic"].default_value = metal
    p.inputs["Roughness"].default_value = rough
    return m

teal = material("Deep teal ceramic", (.035,.42,.47), .32, .22)
gold = material("Brushed gold", (.89,.38,.07), .77, .25)
white = material("Ivory porcelain", (.8,.73,.52), .04, .27)
floor = material("Slate stage", (.075,.11,.14), .18, .36)
red = material("Terracotta", (.56,.11,.055), .15, .32)
def finish(obj, mat, bevel=0):
    obj.data.materials.append(mat)
    if bevel:
        b = obj.modifiers.new("Soft machined edges","BEVEL"); b.width=bevel; b.segments=5
        n = obj.modifiers.new("Weighted normals","WEIGHTED_NORMAL")
    return obj

bpy.ops.mesh.primitive_plane_add(size=200, location=(0,0,-.03))
finish(bpy.context.object,floor)
bpy.ops.mesh.primitive_cube_add(size=2, location=(0,0,.21))
o=bpy.context.object; o.dimensions=(4.9,3.25,.48)
bpy.ops.object.transform_apply(location=False,rotation=False,scale=True); finish(o,white,.14)
bpy.ops.mesh.primitive_uv_sphere_add(segments=64,ring_count=32,radius=.95,location=(-1.1,.05,1.39))
o=finish(bpy.context.object,teal)
for p in o.data.polygons:p.use_smooth=True
bpy.ops.mesh.primitive_torus_add(major_segments=96,minor_segments=40,location=(.62,.25,1.49),major_radius=.83,minor_radius=.28,rotation=(math.radians(72),math.radians(-18),math.radians(20)))
o=finish(bpy.context.object,gold)
for p in o.data.polygons:p.use_smooth=True
bpy.ops.mesh.primitive_cube_add(size=1,location=(1.52,-.7,.98),rotation=(0,0,math.radians(18)))
finish(bpy.context.object,red,.12)
bpy.ops.mesh.primitive_uv_sphere_add(segments=40,ring_count=20,radius=.36,location=(-.15,-1.05,.81))
o=finish(bpy.context.object,gold)
for p in o.data.polygons:p.use_smooth=True

def aim(obj, point):
    obj.rotation_euler=(Vector(point)-obj.location).to_track_quat("-Z","Y").to_euler()

def light(name, loc, power, color, size):
    bpy.ops.object.light_add(type="AREA",location=loc)
    o=bpy.context.object; o.name=name; o.data.energy=power; o.data.color=color; o.data.shape="DISK"; o.data.size=size
    aim(o,(0,0,1))
light("Key",(-4,-4,7),1350,(1,.83,.65),4.5)
light("Fill",(4,-2,4),750,(.56,.76,1),3)
light("Rim",(1,4,6),1900,(1,.67,.35),3)
scene.world.use_nodes=True
scene.world.node_tree.nodes["Background"].inputs["Color"].default_value=(.13,.17,.22,1)
scene.world.node_tree.nodes["Background"].inputs["Strength"].default_value=.35

bpy.ops.object.camera_add(location=(7.2,-9.5,6.6))
cam=bpy.context.object; aim(cam,(0,0,1.02)); cam.data.type="ORTHO"; cam.data.ortho_scale=6.7
scene.camera=cam
layer=scene.view_layers[0]
layer.name="Render"
for p in ("z","normal","diffuse_color","diffuse_direct","diffuse_indirect","glossy_color","glossy_direct","glossy_indirect","ambient_occlusion"):
    setattr(layer,"use_pass_"+p,True)
out=Path(sys.argv[sys.argv.index("--")+1]).resolve()
out.parent.mkdir(parents=True,exist_ok=True)
scene.render.filepath=str(out)
bpy.ops.render.render(write_still=True)
